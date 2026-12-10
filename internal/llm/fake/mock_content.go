package fake

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
)

// Ornek brief disindaki brief'ler icin mock icerik (D71): tema brief'in
// olaylarindan, indirim orani brief'ten gelir. Metinler data/mock_content.json'da.

//go:embed data/mock_content.json
var mockContentJSON []byte

type offerText struct {
	With        string `json:"with"`
	WithNoun    string `json:"with_noun"`
	Without     string `json:"without"`
	WithoutNoun string `json:"without_noun"`
}

type themeText struct {
	Name string                       `json:"name"`
	TR   map[string]map[string]string `json:"tr"`
	EN   map[string]map[string]string `json:"en"`
}

var mockContent = mustUnmarshal[struct {
	Offers map[string]offerText `json:"offers"`
	Themes map[string]themeText `json:"themes"`
}](mockContentJSON, "mock_content.json")

func campaignName(theme string) string { return mockContent.Themes[theme].Name }

// contentEntry brief icin hazir cevap kurar; respond ve fields onu ornek
// brief'lerin cevabi gibi dile, varyanta ve kanala gore keser.
func contentEntry(brief string) entry {
	p := parseBrief(brief)
	th := mockContent.Themes[p.theme()]
	build := func(lang string, texts map[string]map[string]string, variant string) json.RawMessage {
		o := mockContent.Offers[lang]
		offer, noun := o.Without, o.WithoutNoun
		if p.discount > 0 {
			n := strconv.Itoa(p.discount)
			offer, noun = strings.ReplaceAll(o.With, "[[n]]", n), strings.ReplaceAll(o.WithNoun, "[[n]]", n)
		}
		r := strings.NewReplacer("[[offer]]", offer, "[[offer_noun]]", noun)
		out := map[string]string{}
		for k, v := range texts[variant] {
			out[k] = r.Replace(v)
		}
		b, _ := json.Marshal(out)
		return b
	}
	return entry{
		JSON:    build("tr", th.TR, "A"),
		JSONB:   build("tr", th.TR, "B"),
		JSONEN:  build("en", th.EN, "A"),
		JSONENB: build("en", th.EN, "B"),
	}
}
