package domain

import "time"

// Kanallar (D32). Kitle sayisi ve gonderim yalnizca secili kanallar icindir.
const (
	ChannelSMS   = "sms"
	ChannelEmail = "email"
)

// Channels bilinen kanallardir.
func Channels() []string { return []string{ChannelSMS, ChannelEmail} }

// ChannelCount bir kanal icin segmente uyan musterilerin izne gore dagilimidir
// (D37): Eligible izni olanlar, ExcludedNoConsent izni olmadigi icin disarida
// kalanlardir. ByLanguage izinlileri dile gore sayar; sifir olan dil yazilmaz (D66).
type ChannelCount struct {
	Eligible          int            `json:"eligible"`
	ExcludedNoConsent int            `json:"excluded_no_consent"`
	ByLanguage        map[string]int `json:"by_language,omitempty"`
}

// Audience bir segmentin as_of anindaki kitlesidir; Channels yalnizca secili
// kanallari icerir. Languages secili kanallarda izinli alicisi olan dillerdir,
// sabit sirada (tr, en); eski kampanyalarda yoktur (D66).
type Audience struct {
	AsOf      time.Time               `json:"as_of"`
	Channels  map[string]ChannelCount `json:"channels"`
	Languages []string                `json:"languages,omitempty"`
}

// RequiredLanguages icerigin yazilmasi gereken dilleridir. Kitle ya da dil
// bilgisi yoksa (eski kampanya, bos kitle) tr (D66).
func RequiredLanguages(a *Audience) []string {
	if a == nil || len(a.Languages) == 0 {
		return []string{LanguageTR}
	}
	return a.Languages
}
