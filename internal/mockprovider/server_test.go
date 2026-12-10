package mockprovider_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/mockprovider"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

var t0 = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

// quiet is a config with no random failures and no latency.
func quiet() mockprovider.Config {
	return mockprovider.Config{Addr: ":0", Seed: 1, LostDelay: 300 * time.Millisecond}
}

type harness struct {
	srv  *mockprovider.Server
	url  string
	logs *bytes.Buffer
}

func newHarness(t *testing.T, cfg mockprovider.Config) *harness {
	t.Helper()
	logs := &bytes.Buffer{}
	srv := mockprovider.New(cfg, clock.NewFake(t0), slog.New(slog.NewJSONHandler(&syncWriter{w: logs}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	return &harness{srv: srv, url: start(t, srv), logs: logs}
}

// start srv'yi 127.0.0.1'de gercek bir dinleyiciyle calistirir; test bitince kapatir.
func start(t *testing.T, srv *mockprovider.Server) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})
	return "http://" + ln.Addr().String()
}

// Kapanis, kayip mesaj icin bekleyen cevabi beklemez (LostDelay uretimde 7 sn).
func TestShutdown_DoesNotWaitForLostDelay(t *testing.T) {
	cfg := quiet()
	cfg.LostDelay = time.Hour
	h := newHarness(t, cfg)
	h.srv.SetOverride(func(string, string, string) (mockprovider.Action, bool) { return mockprovider.Action{Lost: true}, true })
	go func() { _, _ = h.send(t, &http.Client{Timeout: 2 * time.Second}, "sms", "k", sms(phone)) }()
	require.Eventually(t, func() bool { return len(h.sent(t)) == 1 }, time.Second, 5*time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	require.NoError(t, h.srv.Shutdown(ctx))
	assert.Less(t, time.Since(start), time.Second)
}

// Uygulama Fiber'dir; bilinmeyen yol 404.
func TestUnknownRoute_Is404(t *testing.T) {
	h := newHarness(t, quiet())
	resp, err := http.Get(h.url + "/yok")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

type reply struct {
	Status     int
	RetryAfter string
	MessageID  string `json:"message_id"`
	Duplicate  bool   `json:"duplicate"`
	Error      string `json:"error"`
}

func (h *harness) send(t *testing.T, client *http.Client, channel, key string, body map[string]string) (reply, error) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(http.MethodPost, h.url+"/v1/"+channel, bytes.NewReader(b))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer resp.Body.Close()
	var r reply
	_ = json.NewDecoder(resp.Body).Decode(&r)
	r.Status = resp.StatusCode
	r.RetryAfter = resp.Header.Get("Retry-After")
	return r, nil
}

type sentMessage struct {
	IdempotencyKey string    `json:"idempotency_key"`
	Channel        string    `json:"channel"`
	To             string    `json:"to"`
	Subject        string    `json:"subject"`
	Body           string    `json:"body"`
	MessageID      string    `json:"message_id"`
	ReceivedAt     time.Time `json:"received_at"`
}

func (h *harness) sent(t *testing.T) []sentMessage {
	t.Helper()
	resp, err := http.Get(h.url + "/sent")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var out struct {
		Messages []sentMessage `json:"messages"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	return out.Messages
}

func sms(to string) map[string]string { return map[string]string{"to": to, "body": "Merhaba"} }

const phone = "+905321234567"

func TestSend_AcceptedThenDuplicate(t *testing.T) {
	h := newHarness(t, quiet())
	r, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, r.Status)
	require.NotEmpty(t, r.MessageID)

	again, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, again.Status)
	assert.True(t, again.Duplicate)
	assert.Equal(t, r.MessageID, again.MessageID)

	msgs := h.sent(t)
	require.Len(t, msgs, 1)
	assert.Equal(t, sentMessage{IdempotencyKey: "k1", Channel: "sms", To: phone, Body: "Merhaba", MessageID: r.MessageID, ReceivedAt: t0}, msgs[0])
}

func TestSend_ConcurrentSameKeyOneRecord(t *testing.T) {
	h := newHarness(t, quiet())
	var wg sync.WaitGroup
	statuses := make([]int, 10)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := h.send(t, nil, "sms", "same", sms(phone))
			assert.NoError(t, err)
			statuses[i] = r.Status
		}()
	}
	wg.Wait()
	accepted := 0
	for _, s := range statuses {
		if s == http.StatusAccepted {
			accepted++
		} else {
			assert.Equal(t, http.StatusOK, s)
		}
	}
	assert.Equal(t, 1, accepted)
	assert.Len(t, h.sent(t), 1)
}

func TestSend_InvalidRecipient400(t *testing.T) {
	h := newHarness(t, quiet())
	r, err := h.send(t, nil, "sms", "k1", sms(domain.InvalidPhonePrefix+"1234567"))
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, r.Status)
	assert.Equal(t, "invalid_recipient", r.Error)

	r, err = h.send(t, nil, "email", "k2", map[string]string{"to": "a@" + domain.InvalidEmailDomain, "subject": "s", "body": "b"})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, r.Status)
	assert.Empty(t, h.sent(t))
}

func TestSend_MissingKey400(t *testing.T) {
	h := newHarness(t, quiet())
	r, err := h.send(t, nil, "sms", "", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, r.Status)
	assert.Equal(t, "missing_idempotency_key", r.Error)
}

func TestSend_EmailRequiresSubject(t *testing.T) {
	h := newHarness(t, quiet())
	r, err := h.send(t, nil, "email", "k1", map[string]string{"to": "a@example.com", "body": "b"})
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadRequest, r.Status)
	assert.Equal(t, "invalid_request", r.Error)

	r, err = h.send(t, nil, "email", "k1", map[string]string{"to": "a@example.com", "subject": "s", "body": "<b>b</b>"})
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, r.Status)
	assert.Equal(t, "s", h.sent(t)[0].Subject)
}

func TestSend_LostRecordsThenReplies(t *testing.T) {
	h := newHarness(t, quiet())
	h.srv.SetOverride(func(channel, key, to string) (mockprovider.Action, bool) {
		return mockprovider.Action{Lost: true}, key == "lost"
	})
	short := &http.Client{Timeout: 50 * time.Millisecond}
	_, err := h.send(t, short, "sms", "lost", sms(phone))
	require.Error(t, err, "the client gives up before the reply")

	msgs := h.sent(t)
	require.Len(t, msgs, 1, "the provider accepted it anyway")

	again, err := h.send(t, nil, "sms", "lost", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, again.Status)
	assert.True(t, again.Duplicate)
	assert.Len(t, h.sent(t), 1)
}

func TestSend_LostRepliesAfterDelay(t *testing.T) {
	h := newHarness(t, quiet())
	h.srv.SetOverride(func(string, string, string) (mockprovider.Action, bool) { return mockprovider.Action{Lost: true}, true })
	start := time.Now()
	r, err := h.send(t, nil, "sms", "k", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, r.Status)
	assert.GreaterOrEqual(t, time.Since(start), 300*time.Millisecond)
}

func TestSend_RateLimitedHasRetryAfter(t *testing.T) {
	cfg := quiet()
	cfg.RateLimitRate = 1
	cfg.RetryAfter = 2 * time.Second
	h := newHarness(t, cfg)
	r, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, r.Status)
	assert.Equal(t, "2", r.RetryAfter)
	assert.Empty(t, h.sent(t), "a 429 is not accepted")

	h.srv.SetOverride(func(string, string, string) (mockprovider.Action, bool) {
		return mockprovider.Action{Status: http.StatusTooManyRequests, RetryAfter: "7"}, true
	})
	r, err = h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, "7", r.RetryAfter)
}

func TestSend_FailRate503(t *testing.T) {
	cfg := quiet()
	cfg.FailRate = 1
	h := newHarness(t, cfg)
	r, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusServiceUnavailable, r.Status)
	assert.Empty(t, h.sent(t))
}

func TestSend_SeededBehaviorIsDeterministic(t *testing.T) {
	cfg := quiet()
	cfg.FailRate, cfg.RateLimitRate = 0.3, 0.2
	run := func() []int {
		h := newHarness(t, cfg)
		var out []int
		for i := range 40 {
			r, err := h.send(t, nil, "sms", "k"+string(rune('a'+i%26))+strings.Repeat("x", i/26), sms(phone))
			require.NoError(t, err)
			out = append(out, r.Status)
		}
		return out
	}
	first := run()
	assert.Equal(t, first, run())
	assert.Contains(t, first, http.StatusServiceUnavailable)
	assert.Contains(t, first, http.StatusTooManyRequests)
	assert.Contains(t, first, http.StatusAccepted)
}

func TestDeleteSent_Resets(t *testing.T) {
	h := newHarness(t, quiet())
	_, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodDelete, h.url+"/sent", nil)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
	assert.Empty(t, h.sent(t))
	r, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, r.Status, "keys are forgotten too")
}

func TestHealthzAndMetrics(t *testing.T) {
	h := newHarness(t, quiet())
	_, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	for _, p := range []string{"/healthz", "/metrics"} {
		resp, err := http.Get(h.url + p)
		require.NoError(t, err)
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		assert.Equal(t, http.StatusOK, resp.StatusCode, p)
		if p == "/metrics" {
			assert.Contains(t, string(b), `mock_provider_requests_total{channel="sms",outcome="accepted"} 1`)
		}
	}
}

func TestSend_LogsMasked(t *testing.T) {
	cfg := quiet()
	h := newHarness(t, cfg)
	_, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	_, err = h.send(t, nil, "email", "k2", map[string]string{"to": "ayse.yilmaz@example.com", "subject": "s", "body": "b"})
	require.NoError(t, err)
	_, err = h.send(t, nil, "sms", "k3", sms(domain.InvalidPhonePrefix+"1234567"))
	require.NoError(t, err)
	logs := h.logs.String()
	require.NotEmpty(t, logs)
	assert.NotContains(t, logs, phone)
	assert.NotContains(t, logs, "ayse.yilmaz@example.com")
	assert.NotContains(t, logs, domain.InvalidPhonePrefix+"1234567")
	assert.Contains(t, logs, domain.MaskPhone(phone))
}

// D77: MOCK_STATE_FILE doluysa kabul edilen key'ler dosyaya yazilir; yeniden baslayan
// saglayici ayni key'i tekrar kabul etmez (restart'ta cift gonderim yok). Dosyaya
// alici adresi ve metin yazilmaz.
func TestSend_StateFileSurvivesRestart(t *testing.T) {
	cfg := quiet()
	cfg.StateFile = filepath.Join(t.TempDir(), "state.jsonl")

	first := newHarness(t, cfg)
	r1, err := first.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	require.Equal(t, http.StatusAccepted, r1.Status)

	again := newHarness(t, cfg)
	dup, err := again.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, dup.Status)
	assert.True(t, dup.Duplicate)
	assert.Equal(t, r1.MessageID, dup.MessageID)
	r2, err := again.send(t, nil, "sms", "k2", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, r2.Status)
	assert.NotEqual(t, r1.MessageID, r2.MessageID, "numbering continues after a restart")

	b, err := os.ReadFile(cfg.StateFile)
	require.NoError(t, err)
	assert.NotContains(t, string(b), phone)
	assert.NotContains(t, string(b), "Merhaba")
}

func TestDeleteSent_ClearsStateFile(t *testing.T) {
	cfg := quiet()
	cfg.StateFile = filepath.Join(t.TempDir(), "state.jsonl")
	h := newHarness(t, cfg)
	_, err := h.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	req, err := http.NewRequest(http.MethodDelete, h.url+"/sent", nil)
	require.NoError(t, err)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	res.Body.Close()

	fresh := newHarness(t, cfg)
	r, err := fresh.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.Equal(t, http.StatusAccepted, r.Status, "a reset forgets the keys")
}

// Plan 17 final review: yazma ortasinda coken surec dosyayi yarim satirla birakir;
// sonraki satir ona yapisip kaybolmamali (yoksa ayni key tekrar kabul edilir).
func TestSend_StateFileRepairsPartialLastLine(t *testing.T) {
	cfg := quiet()
	cfg.StateFile = filepath.Join(t.TempDir(), "state.jsonl")
	require.NoError(t, os.WriteFile(cfg.StateFile,
		[]byte(`{"key":"k1","channel":"sms","message_id":"msg-000001"}`+"\n"+`{"key":"k-par`), 0o600))

	h := newHarness(t, cfg)
	r, err := h.send(t, nil, "sms", "k2", sms(phone))
	require.NoError(t, err)
	require.Equal(t, http.StatusAccepted, r.Status)

	again := newHarness(t, cfg)
	dup, err := again.send(t, nil, "sms", "k2", sms(phone))
	require.NoError(t, err)
	assert.True(t, dup.Duplicate, "k2 survives the reload")
	dup1, err := again.send(t, nil, "sms", "k1", sms(phone))
	require.NoError(t, err)
	assert.True(t, dup1.Duplicate)
}
