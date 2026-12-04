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

func mustFallbacks(b []byte) map[string]string {
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil {
		panic("content: data/fallbacks.json okunamadi: " + err.Error())
	}
	for _, k := range []string{PlaceholderFirstName, PlaceholderCity} {
		if strings.TrimSpace(m[k]) == "" {
			panic("content: data/fallbacks.json icinde yedek metin yok: " + k)
		}
	}
	return m
}

// Fallback bir placeholder'in deger bos oldugunda kullanilan yedek metnidir (D20).
// Bilinmeyen ad icin bos doner.
func Fallback(name string) string { return fallbacks[name] }

// Values bir alicinin placeholder degerleridir.
type Values struct {
	FirstName string
	City      string
}

// Render izinli placeholder'lari alicinin degeriyle, deger bossa yedek metinle
// degistirir. Izinsiz placeholder'lar oldugu gibi kalir (dogrulama bunlari engeller).
func Render(text string, v Values) string {
	var b strings.Builder
	for _, p := range split(text) {
		switch p.placeholder {
		case PlaceholderFirstName:
			b.WriteString(valueOr(v.FirstName, PlaceholderFirstName))
		case PlaceholderCity:
			b.WriteString(valueOr(v.City, PlaceholderCity))
		default:
			b.WriteString(p.text)
		}
	}
	return b.String()
}

func valueOr(v, name string) string {
	if strings.TrimSpace(v) == "" {
		return Fallback(name)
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
// max(kitledeki en uzun deger, yedek metin) (D20). Arayuzdeki canli sayac da
// bunu kullanir.
func EffectiveLengths(l Lengths) Lengths {
	return Lengths{
		FirstName: max(l.FirstName, utf8.RuneCountInString(Fallback(PlaceholderFirstName))),
		City:      max(l.City, utf8.RuneCountInString(Fallback(PlaceholderCity))),
	}
}
