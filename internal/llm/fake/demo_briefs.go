package fake

import (
	"context"
	_ "embed"
	"strings"
	"time"
	"unicode"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
)

// DemoBrief arayuzde tiklanabilir ornek brief'tir (GET /config, D35).
type DemoBrief struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Brief string `json:"brief"`
}

type demoEntry struct {
	DemoBrief
	Segment []entry `json:"segment"`
	Content []entry `json:"content"`
}

//go:embed data/demo_briefs.json
var demoJSON []byte

var demos = mustUnmarshal[[]demoEntry](demoJSON, "demo_briefs.json")

var demoIndex = func() map[string]demoEntry {
	m := make(map[string]demoEntry, len(demos))
	for _, d := range demos {
		m[Normalize(d.Brief)] = d
	}
	return m
}()

// DemoBriefs ornek brief'leri katalogdaki sirayla doner.
func DemoBriefs() []DemoBrief {
	out := make([]DemoBrief, len(demos))
	for i, d := range demos {
		out[i] = d.DemoBrief
	}
	return out
}

// Normalize eslesme icin brief'i sadelestirir: bastaki/sondaki bosluklar
// silinir, ardisik bosluklar teke iner, Turkce kurallarla kucuk harfe cevrilir
// ("I" -> dotless i, "\u0130" -> "i").
func Normalize(brief string) string {
	return strings.ToLowerSpecial(unicode.TurkishCase, strings.Join(strings.Fields(brief), " "))
}

// DemoClient uygulamanin mock modudur: yalnizca ornek brief'leri cozer.
// Durumsuzdur; onarim cagrisi (Repair dolu) ikinci hazir cevabi alir.
type DemoClient struct {
	delay time.Duration
}

var _ llm.Client = (*DemoClient)(nil)

// Demo mock istemcisini kurar. chunkDelay icerik parcalari arasindaki
// beklemedir; demoda stream'in gorunmesi icindir.
func Demo(chunkDelay time.Duration) *DemoClient { return &DemoClient{delay: chunkDelay} }

func (d *DemoClient) Mode() string  { return llm.ModeMock }
func (d *DemoClient) Model() string { return model }

func (d *DemoClient) GenerateSegment(ctx context.Context, r llm.SegmentRequest) (llm.Response, error) {
	e, ok := demoIndex[Normalize(r.Brief)]
	if !ok {
		return llm.Response{}, llm.ErrMockUnsupportedBrief
	}
	return respond(ctx, pick(e.Segment, attempt(r.Repair)), nil, 0, nil)
}

func (d *DemoClient) StreamContent(ctx context.Context, r llm.ContentRequest, onText func(string)) (llm.Response, error) {
	e, ok := demoIndex[Normalize(r.Brief)]
	if !ok {
		return llm.Response{}, llm.ErrMockUnsupportedBrief
	}
	return respond(ctx, pick(e.Content, attempt(r.Repair)), r.Channels, d.delay, onText)
}

func attempt(r *llm.Repair) int {
	if r != nil {
		return 1
	}
	return 0
}
