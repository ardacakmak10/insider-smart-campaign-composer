// Package fake, llm.Client'in sahte uygulamalaridir (D18): testler icin
// senaryo tabanli New, uygulamanin mock modu icin ornek brief'leri cozen Demo
// (D35). Ikisi de gercek SDK'yi hic cagirmaz. Turkce ciktilar data/ altindaki
// JSON dosyalarindadir.
package fake

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
)

// Scenario bir test senaryosudur (bolum 9.7).
type Scenario string

const (
	Valid           Scenario = "valid"
	Unmapped        Scenario = "unmapped"
	ForbiddenField  Scenario = "forbidden_field"
	OverLimit       Scenario = "over_limit"
	Repair          Scenario = "repair"
	BrokenJSON      Scenario = "broken_json"
	Timeout         Scenario = "timeout"
	Refusal         Scenario = "refusal"
	MaxTokens       Scenario = "max_tokens"
	Injection       Scenario = "injection"
	EmptyConditions Scenario = "empty_conditions"
)

const model = "mock"

// entry bir denemenin hazir cevabidir: ya gecerli bir JSON nesnesi ya da ham
// (bozuk/yarim olabilen) metin.
type entry struct {
	JSON   json.RawMessage `json:"json"`
	JSONEN json.RawMessage `json:"json_en"`
	// JSONB ve JSONENB A/B testindeki B metinleridir; yoksa A metni kullanilir (D67).
	JSONB   json.RawMessage `json:"json_b"`
	JSONENB json.RawMessage `json:"json_en_b"`
	Raw     *string         `json:"raw"`
	Stop    string          `json:"stop"`
}

type script struct {
	Segment []entry `json:"segment"`
	Content []entry `json:"content"`
}

//go:embed data/scenarios.json
var scenariosJSON []byte

var scenarios = mustUnmarshal[map[Scenario]script](scenariosJSON, "scenarios.json")

func mustUnmarshal[T any](b []byte, name string) T {
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		panic("fake: data/" + name + " okunamadi: " + err.Error())
	}
	return v
}

// Client senaryo tabanli sahte istemcidir. Her turde deneme sayisina gore
// sonraki hazir cevabi verir; liste biterse sonuncuyu tekrarlar.
type Client struct {
	scenario Scenario
	delay    time.Duration

	mu       sync.Mutex
	segCalls int
	conCalls int
}

var _ llm.Client = (*Client)(nil)

// New bir senaryo icin istemci kurar. Bilinmeyen senaryo programlama hatasidir.
func New(s Scenario) *Client {
	if _, ok := scenarios[s]; !ok {
		panic("fake: unknown scenario " + string(s))
	}
	return &Client{scenario: s}
}

func (c *Client) Mode() string  { return llm.ModeMock }
func (c *Client) Model() string { return model }

// Calls toplam cagri sayisidir.
func (c *Client) Calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.segCalls + c.conCalls
}

func (c *Client) GenerateSegment(ctx context.Context, _ llm.SegmentRequest) (llm.Response, error) {
	c.mu.Lock()
	n := c.segCalls
	c.segCalls++
	c.mu.Unlock()
	if c.scenario == Timeout {
		return llm.Response{}, waitForTimeout(ctx)
	}
	return respond(ctx, pick(scenarios[c.scenario].Segment, n), nil, 0, nil)
}

func (c *Client) StreamContent(ctx context.Context, r llm.ContentRequest, onText func(string)) (llm.Response, error) {
	c.mu.Lock()
	n := c.conCalls
	c.conCalls++
	c.mu.Unlock()
	if c.scenario == Timeout {
		return llm.Response{}, waitForTimeout(ctx)
	}
	return respond(ctx, pick(scenarios[c.scenario].Content, n), &r, c.delay, onText)
}

func waitForTimeout(ctx context.Context) error {
	<-ctx.Done()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return llm.ErrTimeout
	}
	return ctx.Err()
}

func pick(entries []entry, n int) entry {
	if len(entries) == 0 {
		return entry{}
	}
	return entries[min(n, len(entries)-1)]
}

// respond hazir cevabi doner. cr nil degilse cevap icerik cevabidir: yalnizca
// secili kanallarin alanlari istenen dillerde kalir ve metin onText'e parca parca akar.
func respond(ctx context.Context, e entry, cr *llm.ContentRequest, delay time.Duration, onText func(string)) (llm.Response, error) {
	if err := ctx.Err(); err != nil {
		return llm.Response{}, err
	}
	raw := text(e, cr)
	if onText != nil {
		if err := stream(ctx, raw, delay, onText); err != nil {
			return llm.Response{}, err
		}
	}
	stop := llm.StopEndTurn
	if e.Stop != "" {
		stop = llm.StopReason(e.Stop)
	}
	return llm.Response{Raw: raw, StopReason: stop, Model: model}, nil
}

func text(e entry, cr *llm.ContentRequest) string {
	if e.Raw != nil {
		return *e.Raw
	}
	if cr == nil {
		var b bytes.Buffer
		_ = json.Compact(&b, e.JSON)
		return b.String()
	}
	// Tek dilde dil nesnesi koktur; cok dilde cikti dil anahtarli ic ice nesnedir (D66).
	if len(cr.Languages) <= 1 {
		lang := "tr"
		if len(cr.Languages) == 1 {
			lang = cr.Languages[0]
		}
		return langObject(e, cr, lang)
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, lang := range cr.Languages {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(quote(lang) + ":" + langObject(e, cr, lang))
	}
	b.WriteByte('}')
	return b.String()
}

// langObject bir dilin nesnesidir: tek varyantta alanlar, A/B'de {"A":{...},"B":{...}} (D67).
func langObject(e entry, cr *llm.ContentRequest, lang string) string {
	if len(cr.Variants) <= 1 {
		return fields(e, cr.Channels, lang, "A")
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, v := range cr.Variants {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(quote(v) + ":" + fields(e, cr.Channels, lang, v))
	}
	b.WriteByte('}')
	return b.String()
}

// fields secili kanallarin alanlarini lang dilinin variant metninden duz bir nesne olarak yazar.
func fields(e entry, channels []string, lang, variant string) string {
	src := e.JSON
	if lang == "en" && e.JSONEN != nil {
		src = e.JSONEN
	}
	if variant == "B" {
		if lang == "en" && e.JSONENB != nil {
			src = e.JSONENB
		} else if lang != "en" && e.JSONB != nil {
			src = e.JSONB
		}
	}
	var all map[string]string
	_ = json.Unmarshal(src, &all)
	var b strings.Builder
	b.WriteByte('{')
	for i, f := range content.Fields(channels) {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(quote(f) + ":" + quote(all[f]))
	}
	b.WriteByte('}')
	return b.String()
}

func quote(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return string(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}

// stream metni 3-8 rune'luk parcalarla, parcalar arasinda delay bekleyerek verir.
func stream(ctx context.Context, raw string, delay time.Duration, onText func(string)) error {
	runes := []rune(raw)
	for i, size := 0, 3; i < len(runes); size = 3 + (size-2)%6 {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(i+size, len(runes))
		onText(string(runes[i:end]))
		i = end
		if delay > 0 && i < len(runes) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	return nil
}
