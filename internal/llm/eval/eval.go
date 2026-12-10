// Package eval, brief -> beklenen kural tablosunu (internal/llm/fake/data/
// parser_eval.json) uygulamanin kendi segment ureticisinden gecirir ve sonucu
// karsilastirir (D75). Mock'la `make test`'te, gercek modelle `make eval`'de
// (anahtar verilirse) ayni tablo kullanilir.
package eval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// Case tablonun bir satiridir: beklenen kosullar ve anlasilmayan ifadeler ya da
// beklenen hata ("no_criteria").
type Case struct {
	Name       string              `json:"name"`
	Brief      string              `json:"brief"`
	Conditions []segment.Condition `json:"conditions"`
	Unmapped   []string            `json:"unmapped"`
	Error      string              `json:"error"`
}

// Result bir satirin sonucudur. Attempts uretimin kac LLM cagrisi surdugudur.
type Result struct {
	Name     string
	Pass     bool
	Skipped  bool
	Attempts int
	Detail   string
}

// Cases gomulu tabloyu okur.
func Cases() ([]Case, error) {
	var cs []Case
	if err := json.Unmarshal(fake.EvalCasesJSON(), &cs); err != nil {
		return nil, fmt.Errorf("parser_eval.json okunamadi: %w", err)
	}
	return cs, nil
}

// Run her satiri gen ile uretir ve karsilastirir. strict (mock): kosullar sirasiyla
// birebir, anlasilmayan ifadeler birebir. strict degil (gercek model): kosullar
// sirasiz kume olarak, anlasilmayanlar yalnizca bos/dolu olarak; model ifadeyi
// farkli kesebilir. Onarimla duzelen satir gecmis sayilir. Mock'ta ornek
// brief'ler atlanir (Skipped).
func Run(ctx context.Context, gen *service.SegmentGenerator, cases []Case, strict bool) []Result {
	demo := map[string]bool{}
	for _, d := range fake.DemoBriefs() {
		demo[fake.Normalize(d.Brief)] = true
	}
	out := make([]Result, 0, len(cases))
	for _, c := range cases {
		// Mock'ta ornek brief'ler hazir senaryo cevabi alir (injection bilerek
		// gecersizdir); yorum degil, atlanir. Parser'in kendisi TestParserEval'de.
		if strict && demo[fake.Normalize(c.Brief)] {
			out = append(out, Result{Name: c.Name, Skipped: true, Detail: "ornek brief: hazir cevap"})
			continue
		}
		res, err := gen.Generate(ctx, c.Brief)
		r := Result{Name: c.Name, Attempts: len(res.Attempts)}
		switch {
		case c.Error != "":
			r.Pass = errors.Is(err, service.ErrMockUnsupportedBrief) || (!strict && err != nil)
			if !r.Pass {
				r.Detail = fmt.Sprintf("hata bekleniyordu (%s), sonuc: %v", c.Error, err)
			}
		case err != nil:
			r.Detail = "uretim hatasi: " + err.Error()
		default:
			r.Pass, r.Detail = compare(c, res.Output, strict)
		}
		out = append(out, r)
	}
	return out
}

func compare(c Case, o segment.Output, strict bool) (bool, string) {
	var got []string
	for _, it := range o.Segment.Segment().Conditions {
		b, _ := json.Marshal(it)
		got = append(got, canonical(b))
	}
	var want []string
	for _, cond := range c.Conditions {
		b, _ := json.Marshal(cond)
		want = append(want, canonical(b))
	}
	if !strict {
		slices.Sort(got)
		slices.Sort(want)
	}
	if !slices.Equal(got, want) {
		return false, fmt.Sprintf("kosullar: beklenen %v, gelen %v", want, got)
	}
	phrases := []string{}
	for _, u := range o.Unmapped {
		phrases = append(phrases, u.Phrase)
	}
	wantPhrases := c.Unmapped
	if wantPhrases == nil {
		wantPhrases = []string{}
	}
	if strict && !slices.Equal(phrases, wantPhrases) {
		return false, fmt.Sprintf("anlasilmayan: beklenen %q, gelen %q", wantPhrases, phrases)
	}
	if !strict && (len(phrases) == 0) != (len(wantPhrases) == 0) {
		return false, fmt.Sprintf("anlasilmayan: beklenen %d ifade, gelen %d", len(wantPhrases), len(phrases))
	}
	return true, ""
}

// canonical bir kosul JSON'unu ayni bicime getirir ("min_count": null ile alanin
// hic yazilmamasi ayni sayilir).
func canonical(b []byte) string {
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return string(b)
	}
	for k, v := range m {
		if v == nil {
			delete(m, k)
		}
	}
	out, _ := json.Marshal(m)
	return string(out)
}
