package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

// Message provider'a giden mesajdir. ID idempotency key'idir (D8).
type Message struct {
	ID      string
	Channel string
	To      string
	Subject *string
	Body    string
}

// Provider bir mesaji gonderir ve sonucu siniflandirir. Hata donmez; her
// sonuc Outcome'dur.
type Provider interface {
	Send(ctx context.Context, m Message) Outcome
}

type httpProvider struct {
	base   string
	client *http.Client
	clk    clock.Clock
}

// NewHTTPProvider bolum 10.2'deki API'yi konusan istemcidir. timeout istegin
// tamamina uygulanir; lease bundan uzundur (D7).
func NewHTTPProvider(baseURL string, timeout time.Duration, clk clock.Clock) Provider {
	return &httpProvider{base: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: timeout}, clk: clk}
}

func (p *httpProvider) Send(ctx context.Context, m Message) Outcome {
	payload := map[string]string{"to": m.To, "body": m.Body}
	if m.Channel == domain.ChannelEmail {
		// E-posta duz metin tutulur; HTML'e cevrilirken escape edilir (D20).
		payload["body"] = content.BodyHTML(m.Body)
		if m.Subject != nil {
			payload["subject"] = *m.Subject
		}
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.base+"/v1/"+m.Channel, bytes.NewReader(b))
	if err != nil {
		return Classify(0, nil, nil, err, p.clk.Now())
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", m.ID)
	resp, err := p.client.Do(req)
	if err != nil {
		return Classify(0, nil, nil, err, p.clk.Now())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return Classify(0, nil, nil, err, p.clk.Now())
	}
	return Classify(resp.StatusCode, resp.Header, body, nil, p.clk.Now())
}
