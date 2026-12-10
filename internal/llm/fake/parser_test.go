package fake_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// evalCase data/parser_eval.json'un bir satiridir: brief ve beklenen kural seti
// ya da beklenen hata (D71).
type evalCase struct {
	Name       string              `json:"name"`
	Brief      string              `json:"brief"`
	Conditions []segment.Condition `json:"conditions"`
	Unmapped   []string            `json:"unmapped"`
	Error      string              `json:"error"`
}

func loadEval(t *testing.T) []evalCase {
	t.Helper()
	b, err := os.ReadFile("data/parser_eval.json")
	require.NoError(t, err)
	var cases []evalCase
	require.NoError(t, json.Unmarshal(b, &cases))
	require.GreaterOrEqual(t, len(cases), 20, "eval tablosu kucuk")
	return cases
}

// canonical kosullari ayni Marshal yolundan gecirir; boylece "min_count": null
// ile alanin hic yazilmamasi ve deger bicimi farklari karsilastirmayi bozmaz.
func canonical(t *testing.T, cs []segment.Condition) string {
	t.Helper()
	out := make([]segment.Condition, len(cs))
	for i, c := range cs {
		if len(c.Value) > 0 {
			var v any
			require.NoError(t, json.Unmarshal(c.Value, &v))
			c.Value, _ = json.Marshal(v)
		}
		out[i] = c
	}
	b, err := json.Marshal(out)
	require.NoError(t, err)
	return string(b)
}

// TestParserEval her satiri parser'a verir; cikti gercek LLM ciktisi gibi
// segment.ParseOutput dogrulamasindan gecmeli ve beklenen kural ile unmapped
// ifadelerine birebir esit olmali.
func TestParserEval(t *testing.T) {
	for _, tc := range loadEval(t) {
		t.Run(tc.Name, func(t *testing.T) {
			raw, err := fake.ParseBrief(tc.Brief)
			if tc.Error != "" {
				require.Equal(t, "no_criteria", tc.Error, "bilinmeyen beklenen hata")
				assert.ErrorIs(t, err, llm.ErrMockUnsupportedBrief)
				return
			}
			require.NoError(t, err)

			out, dropped, errs := segment.ParseOutput(raw)
			require.Empty(t, errs, "parser ciktisi dogrulamadan gecmeli: %s", raw)
			assert.Empty(t, dropped)

			var got []segment.Condition
			for _, it := range out.Segment.Segment().Conditions {
				require.NotNil(t, it.Condition, "parser any_of uretmez")
				got = append(got, *it.Condition)
			}
			assert.Equal(t, canonical(t, tc.Conditions), canonical(t, got))

			phrases := []string{}
			for _, u := range out.Unmapped {
				phrases = append(phrases, u.Phrase)
				assert.NotEmpty(t, u.Reason)
			}
			assert.Equal(t, tc.Unmapped, phrases)
			assert.NotEmpty(t, out.CampaignName)
		})
	}
}

// Her eval brief'inin mock icerigi (iki dil, A/B, iki kanal) gercek icerik
// dogrulamasindan karamsar uzunluklarla gecmeli; boylece hicbir tema onayi
// limit asimiyla engellemez.
func TestMockContent_PassesValidation(t *testing.T) {
	langs, variants := []string{"tr", "en"}, []string{"A", "B"}
	worst := content.Lengths{FirstName: 30, City: 20}
	demo := map[string]bool{}
	for _, d := range fake.DemoBriefs() {
		demo[fake.Normalize(d.Brief)] = true
	}
	for _, tc := range loadEval(t) {
		t.Run(tc.Name, func(t *testing.T) {
			if demo[fake.Normalize(tc.Brief)] {
				// Ornek brief'ler hazir cevaplarini alir; over_limit ve repair
				// limit asimini ve onarimi gostermek icin bilerek hatalidir.
				t.Skip("ornek brief: hazir cevap")
			}
			r := llm.ContentRequest{Brief: tc.Brief, Channels: both, Languages: langs, Variants: variants, MaxTokens: 16000}
			resp, err := fake.Demo(0).StreamContent(context.Background(), r, func(string) {})
			require.NoError(t, err)
			cs, errs := content.ParseSlots([]byte(resp.Raw), both, langs, variants)
			require.Empty(t, errs, "%s", resp.Raw)
			for slot, c := range cs {
				assert.Empty(t, content.Validate(c, both, worst), "slot %s", slot)
				assert.NotContains(t, c.SMSBody+c.EmailSubject+c.EmailBody, "[[", "slot %s doldurulmamis yer tutucu", slot)
			}
		})
	}
}

// Parser hicbir zaman katalog disi bir alan ya da olay uretmez ve kitleyi
// genisletmez: unmapped varsa kosullar yine de dogrulanmis olmali.
func TestParseBrief_IsDeterministic(t *testing.T) {
	brief := "Son 30 g\u00fcnde sepete \u00fcr\u00fcn ekleyen kad\u0131n m\u00fc\u015fterilere kampanya duyur."
	a, err := fake.ParseBrief(brief)
	require.NoError(t, err)
	b, err := fake.ParseBrief(brief)
	require.NoError(t, err)
	assert.Equal(t, string(a), string(b))
}
