package content

import (
	_ "embed"
	"encoding/json"
	"html"
	"strings"
	"unicode/utf8"
)

//go:embed data/fallbacks.json
var fallbacksJSON []byte

var fallbacks = mustFallbacks(fallbacksJSON)

// Diller; yedek metinler her biri icin vardir (D66).
var languages = []string{"tr", "en"}

func mustFallbacks(b []byte) map[string]map[string]string {
	var m map[string]map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		panic("content: data/fallbacks.json okunamadi: " + err.Error())
	}
	for _, lang := range languages {
		for _, k := range []string{PlaceholderFirstName, PlaceholderCity} {
			if strings.TrimSpace(m[lang][k]) == "" {
				panic("content: data/fallbacks.json icinde yedek metin yok: " + lang + "." + k)
			}
		}
	}
	return m
}

// Fallback bir placeholder'in deger bos oldugunda kullanilan, alicinin dilindeki
// yedek metnidir (D20, D66). Bilinmeyen dil tr sayilir; bilinmeyen ad icin bos doner.
func Fallback(lang, name string) string {
	if _, ok := fallbacks[lang]; !ok {
		lang = "tr"
	}
	return fallbacks[lang][name]
}

// Values bir alicinin placeholder degerleri ve dilidir.
type Values struct {
	FirstName string
	City      string
	Language  string
}

// Render izinli placeholder'lari alicinin degeriyle, deger bossa yedek metinle
// degistirir. Izinsiz placeholder'lar oldugu gibi kalir (dogrulama bunlari engeller).
func Render(text string, v Values) string {
	var b strings.Builder
	for _, p := range split(text) {
		switch p.placeholder {
		case PlaceholderFirstName:
			b.WriteString(valueOr(v.FirstName, v.Language, PlaceholderFirstName))
		case PlaceholderCity:
			b.WriteString(valueOr(v.City, v.Language, PlaceholderCity))
		default:
			b.WriteString(p.text)
		}
	}
	return b.String()
}

func valueOr(v, lang, name string) string {
	if strings.TrimSpace(v) == "" {
		return Fallback(lang, name)
	}
	return v
}

// BodyHTML duz metin e-posta govdesini HTML'e cevirir: once escape, sonra
// satir sonlari <br> olur. LLM'in yazdigi HTML hicbir zaman calismaz (D20).
func BodyHTML(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
}

// EffectiveLengths her placeholder icin limit kontrolunde sayilan uzunluktur:
// max(kitledeki en uzun deger, dillerin en uzun yedek metni) (D20). Dilden
// bagimsiz ve tutucudur (D66). Arayuzdeki canli sayac da bunu kullanir.
func EffectiveLengths(l Lengths) Lengths {
	for _, lang := range languages {
		l.FirstName = max(l.FirstName, utf8.RuneCountInString(Fallback(lang, PlaceholderFirstName)))
		l.City = max(l.City, utf8.RuneCountInString(Fallback(lang, PlaceholderCity)))
	}
	return l
}
