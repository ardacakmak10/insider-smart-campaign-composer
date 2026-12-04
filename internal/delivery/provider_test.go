package delivery_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

func sp(s string) *string { return &s }

func TestHTTPProvider_SendsIdempotencyKeyAndEscapedEmail(t *testing.T) {
	type seen struct {
		path, key, ctype string
		body             map[string]string
	}
	got := make(chan seen, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]string
		_ = json.Unmarshal(b, &m)
		got <- seen{r.URL.Path, r.Header.Get("Idempotency-Key"), r.Header.Get("Content-Type"), m}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"message_id":"m-1"}`))
	}))
	defer srv.Close()
	p := delivery.NewHTTPProvider(srv.URL, time.Second, clock.NewFake(t0))

	o := p.Send(context.Background(), delivery.Message{ID: "id-1", Channel: "sms", To: "+905321234567", Body: "Merhaba"})
	assert.Equal(t, delivery.KindSent, o.Kind)
	assert.Equal(t, "m-1", o.MessageID)
	s := <-got
	assert.Equal(t, "/v1/sms", s.path)
	assert.Equal(t, "id-1", s.key)
	assert.Equal(t, "application/json", s.ctype)
	assert.Equal(t, map[string]string{"to": "+905321234567", "body": "Merhaba"}, s.body)

	p.Send(context.Background(), delivery.Message{ID: "id-2", Channel: "email", To: "a@example.com",
		Subject: sp("Konu"), Body: "<b>x</b>\nsatir"})
	s = <-got
	assert.Equal(t, "/v1/email", s.path)
	assert.Equal(t, "Konu", s.body["subject"])
	assert.Equal(t, "&lt;b&gt;x&lt;/b&gt;<br>satir", s.body["body"], "LLM HTML is never sent as is (D20)")
}

func TestHTTPProvider_TimeoutIsRetry(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	p := delivery.NewHTTPProvider(srv.URL, 50*time.Millisecond, clock.NewFake(t0))
	o := p.Send(context.Background(), delivery.Message{ID: "id", Channel: "sms", To: "+905321234567", Body: "x"})
	assert.Equal(t, delivery.KindRetry, o.Kind)
	assert.Equal(t, "timeout", o.Code)
}

func TestHTTPProvider_RateLimitedReadsHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "4")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	o := delivery.NewHTTPProvider(srv.URL, time.Second, clock.NewFake(t0)).
		Send(context.Background(), delivery.Message{ID: "id", Channel: "sms", To: "+905321234567", Body: "x"})
	require.Equal(t, delivery.KindRateLimited, o.Kind)
	assert.Equal(t, 4*time.Second, o.RetryAfter)
}
