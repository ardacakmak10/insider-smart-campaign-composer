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
// kalanlardir.
type ChannelCount struct {
	Eligible          int `json:"eligible"`
	ExcludedNoConsent int `json:"excluded_no_consent"`
}

// Audience bir segmentin as_of anindaki kitlesidir; Channels yalnizca secili
// kanallari icerir.
type Audience struct {
	AsOf     time.Time               `json:"as_of"`
	Channels map[string]ChannelCount `json:"channels"`
}
