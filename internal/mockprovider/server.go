package mockprovider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

// Action bir istege verilecek cevaptir. Status 202 ya da Lost: mesaj kabul
// edilir. Diger statuler mesaji kaydetmez; RetryAfter doluysa header'a yazilir.
type Action struct {
	Status     int
	RetryAfter string
	Lost       bool
}

// Override testlerin belirli istekler icin sonucu secmesidir. ok false ise
// seed'li rastgele secim kullanilir.
type Override func(channel, key, to string) (a Action, ok bool)

// Message kabul edilmis bir mesajdir (GET /sent).
type Message struct {
	IdempotencyKey string    `json:"idempotency_key"`
	Channel        string    `json:"channel"`
	To             string    `json:"to"`
	Subject        string    `json:"subject,omitempty"`
	Body           string    `json:"body"`
	MessageID      string    `json:"message_id"`
	ReceivedAt     time.Time `json:"received_at"`
}

// Server mock provider'in HTTP uclaridir.
type Server struct {
	cfg      Config
	clk      clock.Clock
	log      *slog.Logger
	mux      *http.ServeMux
	requests *prometheus.CounterVec

	mu       sync.Mutex
	rnd      *rand.Rand
	override Override
	byKey    map[string]string // idempotency key -> message_id
	messages []Message
	next     int
}

func New(cfg Config, clk clock.Clock, log *slog.Logger) *Server {
	reg := prometheus.NewRegistry()
	s := &Server{
		cfg: cfg, clk: clk, log: log, mux: http.NewServeMux(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mock_provider_requests_total", Help: "Mock provider'a gelen istekler, sonuca gore.",
		}, []string{"channel", "outcome"}),
		rnd:   rand.New(rand.NewPCG(cfg.Seed, cfg.Seed)),
		byKey: map[string]string{},
	}
	s.loadState()
	reg.MustRegister(s.requests)
	s.mux.HandleFunc("POST /v1/sms", s.send(domain.ChannelSMS))
	s.mux.HandleFunc("POST /v1/email", s.send(domain.ChannelEmail))
	s.mux.HandleFunc("GET /sent", s.listSent)
	s.mux.HandleFunc("DELETE /sent", s.resetSent)
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	s.mux.Handle("GET /metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// SetOverride testler icindir; nil secimi yeniden rastgele yapar.
func (s *Server) SetOverride(o Override) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.override = o
}

type sendRequest struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

func mask(channel, to string) string {
	if channel == domain.ChannelEmail {
		return domain.MaskEmail(to)
	}
	return domain.MaskPhone(to)
}

func (s *Server) send(channel string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if key == "" {
			s.reply(w, channel, "missing_key", http.StatusBadRequest, map[string]any{"error": "missing_idempotency_key"})
			return
		}
		var in sendRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil ||
			in.To == "" || in.Body == "" || (channel == domain.ChannelEmail && in.Subject == "") {
			s.reply(w, channel, "invalid_request", http.StatusBadRequest, map[string]any{"error": "invalid_request"})
			return
		}
		log := s.log.With("channel", channel, "to", mask(channel, in.To), "idempotency_key", key)
		if domain.IsInvalidRecipient(channel, in.To) {
			log.Info("gecersiz alici reddedildi")
			s.reply(w, channel, "invalid_recipient", http.StatusBadRequest, map[string]any{"error": "invalid_recipient"})
			return
		}

		act, latency, id, dup := s.decide(channel, key, in)
		if dup {
			log.Info("ayni key tekrar geldi; ilk cevap donuyor", "message_id", id)
			s.reply(w, channel, "duplicate", http.StatusOK, map[string]any{"message_id": id, "duplicate": true})
			return
		}
		wait := latency
		if act.Lost {
			wait = s.cfg.LostDelay
		}
		if !sleep(r, wait) {
			return
		}
		switch {
		case act.Lost || act.Status == http.StatusAccepted:
			log.Debug("mesaj kabul edildi", "message_id", id, "lost", act.Lost)
			s.reply(w, channel, "accepted", http.StatusAccepted, map[string]any{"message_id": id})
		case act.Status == http.StatusTooManyRequests:
			if act.RetryAfter != "" {
				w.Header().Set("Retry-After", act.RetryAfter)
			}
			log.Info("hiz siniri: 429")
			s.reply(w, channel, "rate_limited", act.Status, map[string]any{"error": "rate_limited"})
		default:
			log.Info("saglayici hatasi", "status", act.Status)
			s.reply(w, channel, "error", act.Status, map[string]any{"error": "unavailable"})
		}
	}
}

// decide sonucu tek kilit altinda secer: ayni key ile eszamanli iki istek
// tek kayit uretir. Kabul edilen mesaj cevap beklenmeden kaydedilir.
func (s *Server) decide(channel, key string, in sendRequest) (act Action, latency time.Duration, id string, dup bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id, ok := s.byKey[key]; ok {
		return Action{}, 0, id, true
	}
	latency = s.cfg.LatencyMin
	if span := s.cfg.LatencyMax - s.cfg.LatencyMin; span > 0 {
		latency += time.Duration(s.rnd.Float64() * float64(span))
	}
	ok := false
	if s.override != nil {
		act, ok = s.override(channel, key, in.To)
	}
	if !ok {
		act = s.random()
	}
	if act.Lost || act.Status == http.StatusAccepted {
		s.next++
		id = fmt.Sprintf("msg-%06d", s.next)
		s.byKey[key] = id
		s.appendState(stateLine{Key: key, Channel: channel, MessageID: id})
		s.messages = append(s.messages, Message{IdempotencyKey: key, Channel: channel, To: in.To,
			Subject: in.Subject, Body: in.Body, MessageID: id, ReceivedAt: s.clk.Now()})
	}
	return act, latency, id, false
}

func (s *Server) random() Action {
	r := s.rnd.Float64()
	switch {
	case r < s.cfg.RateLimitRate:
		secs := int(math.Ceil(s.cfg.RetryAfter.Seconds()))
		return Action{Status: http.StatusTooManyRequests, RetryAfter: strconv.Itoa(secs)}
	case r < s.cfg.RateLimitRate+s.cfg.FailRate:
		return Action{Status: http.StatusServiceUnavailable}
	case r < s.cfg.RateLimitRate+s.cfg.FailRate+s.cfg.LostRate:
		return Action{Lost: true}
	default:
		return Action{Status: http.StatusAccepted}
	}
}

// sleep d kadar bekler; istemci giderse false doner (cevap yazilmaz).
func sleep(r *http.Request, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-r.Context().Done():
		return false
	}
}

func (s *Server) reply(w http.ResponseWriter, channel, outcome string, status int, body any) {
	s.requests.WithLabelValues(channel, outcome).Inc()
	writeJSON(w, status, body)
}

func (s *Server) listSent(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	out := append([]Message{}, s.messages...)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"messages": out})
}

func (s *Server) resetSent(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	s.messages, s.byKey = nil, map[string]string{}
	s.clearState()
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// --- kalici idempotency kaydi (D77) ---

// stateLine durum dosyasinin bir satiridir. Alici adresi ve metin yazilmaz.
type stateLine struct {
	Key       string `json:"key"`
	Channel   string `json:"channel"`
	MessageID string `json:"message_id"`
}

// loadState durum dosyasini okur: key'leri ve numaralamayi geri kurar. Dosya
// yoksa bos baslar; bozuk satir atlanir ve loglanir.
func (s *Server) loadState() {
	if s.cfg.StateFile == "" {
		return
	}
	b, err := os.ReadFile(s.cfg.StateFile)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.log.Error("durum dosyasi okunamadi", "error", err)
		return
	}
	// Yazma ortasinda coken surec son satiri yarim birakir; yeni satir ona yapisip
	// kaybolmasin diye yarim satir kesilir (kabul edilmis ama yazilamamis tek key).
	if n := len(b); n > 0 && b[n-1] != '\n' {
		keep := bytes.LastIndexByte(b, '\n') + 1
		if err := os.Truncate(s.cfg.StateFile, int64(keep)); err != nil {
			s.log.Error("durum dosyasindaki yarim satir kesilemedi", "error", err)
		} else {
			s.log.Warn("durum dosyasindaki yarim son satir atildi")
		}
		b = b[:keep]
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var l stateLine
		if err := json.Unmarshal([]byte(line), &l); err != nil || l.Key == "" {
			s.log.Warn("durum dosyasinda bozuk satir atlandi")
			continue
		}
		s.byKey[l.Key] = l.MessageID
		var n int
		if _, err := fmt.Sscanf(l.MessageID, "msg-%d", &n); err == nil && n > s.next {
			s.next = n
		}
	}
	s.log.Info("durum dosyasi okundu", "keys", len(s.byKey))
}

// appendState kabul edilen bir key'i dosyaya ekler; s.mu tutulurken cagrilir.
func (s *Server) appendState(l stateLine) {
	if s.cfg.StateFile == "" {
		return
	}
	f, err := os.OpenFile(s.cfg.StateFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		s.log.Error("durum dosyasina yazilamadi", "error", err)
		return
	}
	defer f.Close()
	b, _ := json.Marshal(l)
	if _, err := f.Write(append(b, '\n')); err != nil {
		s.log.Error("durum dosyasina yazilamadi", "error", err)
	}
}

// clearState DELETE /sent ile dosyayi bosaltir; s.mu tutulurken cagrilir.
func (s *Server) clearState() {
	if s.cfg.StateFile == "" {
		return
	}
	if err := os.WriteFile(s.cfg.StateFile, nil, 0o600); err != nil {
		s.log.Error("durum dosyasi bosaltilamadi", "error", err)
	}
}
