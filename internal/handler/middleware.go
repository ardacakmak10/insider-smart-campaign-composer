package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"
)

// RequireJSON, govdeli durum degistiren isteklerde Content-Type'in
// application/json olmasini zorunlu kilar. Basit bir HTML formu bu basligi
// gonderemedigi icin SameSite cookie'ye ek bir CSRF savunmasidir (D4).
func RequireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if hasBody(r) && !isJSON(r.Header.Get("Content-Type")) {
				WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type",
					"Content-Type application/json olmali", nil)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func hasBody(r *http.Request) bool {
	return r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0
}

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && mt == "application/json"
}

type ctxKey int

const requestIDKey ctxKey = 0

// safeRequestID, istemcinin gonderebilecegi kimlik bicimidir. Disindaki her
// deger yok sayilir; boylece cevap basligina ve loglara rastgele bayt gitmez.
var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestID, her istege bir kimlik verir: istemci gecerli bir X-Request-ID
// gonderdiyse o, gondermediyse rastgele bir deger. Kimlik cevap basligina ve
// log satirlarina yazilir.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !safeRequestID.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// RequestIDFrom, context'teki istek kimligini doner; yoksa bos string.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Recover, handler'daki bir panigi yakalar, ayrintisini (stack dahil) loglar ve
// istemciye ayrinti sizdirmadan tek formatta 500 doner. Cevap yazilmaya
// baslanmissa (ornegin SSE akisi) govdeye hata eklenmez; baglanti kapanir.
func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			defer func() {
				if p := recover(); p != nil {
					if p == http.ErrAbortHandler {
						panic(p)
					}
					log.Error("panic", "panic", p, "path", r.URL.Path,
						"request_id", RequestIDFrom(r.Context()), "stack", string(debug.Stack()))
					if !sw.wroteHeader {
						WriteError(sw, http.StatusInternalServerError, "internal", "Beklenmeyen bir hata olustu", nil)
					}
				}
			}()
			next.ServeHTTP(sw, r)
		})
	}
}

// AccessLog, her istegi tek satir olarak loglar. Sorgu dizesi loglanmaz;
// icinde kisisel veri olabilir (D23).
func AccessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Istek suresi olcumu; is mantigi degil, clock gerekmez.
			start := time.Now() //nolint:forbidigo
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)
			log.Info("http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", RequestIDFrom(r.Context()),
			)
		})
	}
}

// statusWriter, yazilan statusu ve cevabin baslayip baslamadigini izler.
type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (s *statusWriter) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(b)
}

// Flush, SSE gibi akan cevaplarin tamponlanmadan gitmesi icin gerekir.
func (s *statusWriter) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap, http.ResponseController'in (ornegin SSE'de yazma suresini uzatmak
// icin) alttaki writer'a ulasmasini saglar.
func (s *statusWriter) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}
