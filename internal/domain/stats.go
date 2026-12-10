package domain

import "time"

// CampaignStats bir kampanyanin dashboard ozetidir (bolum 8, D24, D38, D39).
// Alici her zaman maskelidir (D23).
type CampaignStats struct {
	CampaignID       int64      `json:"campaign_id"`
	Status           string     `json:"status"`
	AsOf             time.Time  `json:"as_of"`
	StartedAt        *time.Time `json:"started_at"`
	EndedAt          *time.Time `json:"ended_at"`
	Total            int        `json:"total"`
	Sent             int        `json:"sent"`
	Queued           int        `json:"queued"`
	Retrying         int        `json:"retrying"`
	InFlight         int        `json:"in_flight"`
	Failed           int        `json:"failed"`
	SkippedNoConsent int        `json:"skipped_no_consent"`
	Cancelled        int        `json:"cancelled"`
	// Unknown teslimi belirsiz satirlardir (D76).
	Unknown      int            `json:"unknown"`
	Channels     []ChannelStats `json:"channels"`
	RecentErrors []RecentError  `json:"recent_errors"`
	// ByVariant A/B acikken varyant basina sayimdir; kapaliyken bos dizi (D67).
	ByVariant []VariantStats `json:"by_variant"`
}

// VariantStats bir varyantin gonderim sayimidir. Queued henuz sonuclanmamis
// (pending ya da in_flight) satirlardir.
type VariantStats struct {
	Variant string `json:"variant"`
	Sent    int    `json:"sent"`
	Failed  int    `json:"failed"`
	Queued  int    `json:"queued"`
	// Unknown teslimi belirsiz satirlardir (D76).
	Unknown int `json:"unknown"`
}

// ChannelStats bir kanalin son 60 sn'lik gonderimi ve 429 durumudur.
// PerSecond'da [0] en eski saniyedir.
type ChannelStats struct {
	Channel          string     `json:"channel"`
	PerSecond        []int      `json:"per_second"`
	AvgPerSec        float64    `json:"avg_per_sec"`
	LimitPerSec      int        `json:"limit_per_sec"`
	PausedUntil      *time.Time `json:"paused_until"`
	Last429At        *time.Time `json:"last_429_at"`
	LastRetryAfterMs int64      `json:"last_retry_after_ms"`
	RescheduledCount int64      `json:"rescheduled_count"`
}

// RecentError hatasi olan bir mesajin son halidir (D39).
type RecentError struct {
	At            time.Time  `json:"at"`
	Channel       string     `json:"channel"`
	To            string     `json:"to"`
	Code          string     `json:"code"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt *time.Time `json:"next_attempt_at"`
}
