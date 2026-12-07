package domain

import (
	"encoding/json"
	"slices"
	"time"
)

// Kampanya durumlari (bolum 7). scheduled zamanlanmis gonderim bonusuna aittir (D44).
const (
	StatusDraft           = "draft"
	StatusPendingApproval = "pending_approval"
	StatusApproved        = "approved"
	StatusRejected        = "rejected"
	StatusScheduled       = "scheduled"
	StatusSending         = "sending"
	StatusStopped         = "stopped"
	StatusCompleted       = "completed"
	StatusPaused          = "paused"
)

// Statuses bilinen durumlardir; migration'daki CHECK listesiyle ayni sirada.
func Statuses() []string {
	return []string{StatusDraft, StatusPendingApproval, StatusApproved, StatusRejected,
		StatusScheduled, StatusSending, StatusStopped, StatusCompleted, StatusPaused}
}

// Audit log olay turleri (D2, bolum 6.3).
const (
	EventCreated            = "created"
	EventSegmentGenerated   = "segment_generated"
	EventSuggestionAccepted = "suggestion_accepted"
	EventContentGenerated   = "content_generated"
	EventContentConfirmed   = "content_confirmed"
	EventEdited             = "edited"
	EventSubmitted          = "submitted"
	EventApproved           = "approved"
	EventRejected           = "rejected"
	EventScheduled          = "scheduled"
	EventStarted            = "started"
	EventStopped            = "stopped"
	EventCompleted          = "completed"
	EventPaused             = "paused"
	EventResumed            = "resumed"
)

// EventTypes bilinen olay turleridir; migration'daki CHECK listesiyle ayni sirada.
func EventTypes() []string {
	return []string{EventCreated, EventSegmentGenerated, EventSuggestionAccepted, EventContentGenerated,
		EventContentConfirmed, EventEdited, EventSubmitted, EventApproved, EventRejected,
		EventScheduled, EventStarted, EventStopped, EventCompleted, EventPaused, EventResumed}
}

// Campaign bir kampanyanin API'de gorunen halidir. Alici bilgisi icermez.
// Segment ve Unmapped dogrulanmis JSON'dur; icerik alanlari secili olmayan
// kanal icin nil'dir (D32).
type Campaign struct {
	ID                 int64           `json:"id"`
	Name               string          `json:"name"`
	CreatedBy          int64           `json:"created_by"`
	CreatedByName      string          `json:"created_by_name"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	Version            int             `json:"version"`
	Channels           []string        `json:"channels"`
	Brief              string          `json:"brief"`
	Segment            json.RawMessage `json:"segment"`
	Unmapped           json.RawMessage `json:"unmapped"`
	SegmentDescription string          `json:"segment_description"`
	Audience           *Audience       `json:"audience"`
	Contents           []Content       `json:"contents"`
	ContentErrors      json.RawMessage `json:"content_errors"`
	ContentStale       bool            `json:"content_stale"`
	Status             string          `json:"status"`
	SubmittedAt        *time.Time      `json:"submitted_at"`
	ApprovedBy         *int64          `json:"approved_by"`
	ApprovedAt         *time.Time      `json:"approved_at"`
	RejectedBy         *int64          `json:"rejected_by"`
	RejectionReason    *string         `json:"rejection_reason"`
	ScheduledAt        *time.Time      `json:"scheduled_at"`
	StartedAt          *time.Time      `json:"started_at"`
	StoppedAt          *time.Time      `json:"stopped_at"`
	CompletedAt        *time.Time      `json:"completed_at"`
	// Progress yalnizca listede ve gonderimi baslamis kampanyalarda doludur.
	Progress *Progress `json:"progress,omitempty"`
}

// Progress bir kampanyanin gonderim satirlarindan kacinin bittigini soyler.
// Done: sent, failed, skipped_no_consent ve cancelled.
type Progress struct {
	Total int `json:"total"`
	Done  int `json:"done"`
}

// Icerik dilleri; sabit sirada ve migration'daki CHECK listesiyle ayni (D66).
const (
	LanguageTR = "tr"
	LanguageEN = "en"
)

func Languages() []string { return []string{LanguageTR, LanguageEN} }

// VariantA tek varyanttir; A/B varyantlari ayni tabloya B satiri ekler.
const VariantA = "A"

// Content bir dilin metinleridir (campaign_contents satiri). Secili olmayan
// kanalin alanlari nil'dir (D32).
type Content struct {
	Language     string  `json:"language"`
	Variant      string  `json:"variant"`
	SMSBody      *string `json:"sms_body"`
	EmailSubject *string `json:"email_subject"`
	EmailBody    *string `json:"email_body"`
}

// ContentFor dilin A satirini doner; yoksa nil. Donen isaretci c.Contents'in icini gosterir.
func (c Campaign) ContentFor(lang string) *Content {
	for i := range c.Contents {
		if c.Contents[i].Language == lang && c.Contents[i].Variant == VariantA {
			return &c.Contents[i]
		}
	}
	return nil
}

// EnsureContent dilin A satirini doner; yoksa bos bir satir ekler.
func (c *Campaign) EnsureContent(lang string) *Content {
	if ct := c.ContentFor(lang); ct != nil {
		return ct
	}
	c.Contents = append(c.Contents, Content{Language: lang, Variant: VariantA})
	return &c.Contents[len(c.Contents)-1]
}

// HasContent herhangi bir dilde secili kanallardan en az birinin icerik alani dolu mu soyler.
func (c Campaign) HasContent() bool {
	filled := func(p *string) bool { return p != nil && *p != "" }
	for _, ct := range c.Contents {
		if slices.Contains(c.Channels, ChannelSMS) && filled(ct.SMSBody) {
			return true
		}
		if slices.Contains(c.Channels, ChannelEmail) && (filled(ct.EmailSubject) || filled(ct.EmailBody)) {
			return true
		}
	}
	return false
}

// CampaignEvent audit log satiridir. ActorID sistem olaylarinda (worker'in
// yazdigi completed) nil'dir ve JSON'da null yazilir.
type CampaignEvent struct {
	ID         int64           `json:"id"`
	CampaignID int64           `json:"campaign_id"`
	ActorID    *int64          `json:"actor_id"`
	ActorName  string          `json:"actor_name"`
	Type       string          `json:"type"`
	Payload    json.RawMessage `json:"payload"`
	CreatedAt  time.Time       `json:"created_at"`
}
