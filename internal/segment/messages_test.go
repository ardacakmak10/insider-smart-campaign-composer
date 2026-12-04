package segment_test

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] > 0x7f {
			return false
		}
	}
	return true
}

// Mesajlar onarim denemesinde Claude'a gider: Ingilizce, ASCII ve kisa.
// LLM'den gelen deger kirpilir; katalog degerleri kacisla (\uXXXX) birebir yazilir.
func TestErrors_AreASCIIAndBounded(t *testing.T) {
	sch := string(rune(0x15f))
	huge := strings.Repeat(sch, 100000)
	inputs := [][]byte{
		seg(attr("city", "eq", `"`+huge+`"`)),
		seg(attr("city", "in", `["Ankara","`+huge+`"]`)),
		seg(attr(huge, "eq", `"x"`)),
		seg(attr("city", huge, `"Ankara"`)),
		seg(event(huge, huge, "30", "null")),
		seg(`{"kind":"attribute","field":"language","op":"eq","value":"tr","` + huge + `":1}`),
		[]byte(`{"conditions":[` + lang + `],"` + sch + `":1}`),
	}
	for _, raw := range inputs {
		_, errs := segment.Parse(raw)
		require.NotEmpty(t, errs)
		for _, e := range errs {
			assert.True(t, isASCII(e.Path), "path ASCII degil: %.80s", e.Path)
			assert.True(t, isASCII(e.Message), "message ASCII degil: %.80s", e.Message)
			assert.LessOrEqual(t, utf8.RuneCountInString(e.Path), 500, "%.80s", e.Path)
			assert.LessOrEqual(t, len(e.Message), 600, "%.80s", e.Message)
		}
	}
}

func TestErrors_ShowExactSpellingOfAllowedCity(t *testing.T) {
	_, errs := segment.Parse(seg(attr("city", "eq", `"Istanbul"`)))
	require.Len(t, errs, 1)
	assert.Contains(t, errs[0].Message, `"Istanbul"`)
	assert.Contains(t, errs[0].Message, strconv.QuoteToASCII(istanbul), "dogru yazim kacisla mesajda")
}

func TestErrors_UnknownKeyPathStaysReadable(t *testing.T) {
	_, errs := segment.Parse(seg(`{"kind":"attribute","field":"language","op":"eq","value":"tr","extra_note":1}`))
	assert.Equal(t, map[string]string{"conditions[0].extra_note": "unknown_field"}, codes(errs))
}
