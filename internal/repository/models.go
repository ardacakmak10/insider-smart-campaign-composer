package repository

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// GORM modelleri tablolarin guncel halidir (sema migrations/ adimlarindadir).
// Zaman alanlari her zaman acikca yazilir: GORM'un otomatik created_at /
// updated_at doldurmasi kapali (autoCreateTime:false, autoUpdateTime:false), cunku
// zaman clock'tan gelir (D27).

type userRow struct {
	ID           int64 `gorm:"primaryKey"`
	Email        string
	Name         string
	PasswordHash string
	CreatedAt    time.Time `gorm:"autoCreateTime:false"`
}

func (userRow) TableName() string { return "users" }

func (u userRow) domain() domain.User { return domain.User{ID: u.ID, Email: u.Email, Name: u.Name} }

type sessionRow struct {
	ID        int64 `gorm:"primaryKey"`
	UserID    int64
	User      userRow `gorm:"foreignKey:UserID"`
	TokenHash []byte
	ExpiresAt time.Time
	CreatedAt time.Time `gorm:"autoCreateTime:false"`
}

func (sessionRow) TableName() string { return "sessions" }

type customerRow struct {
	ID               int64 `gorm:"primaryKey"`
	FirstName        string
	LastName         string
	Email            string
	Phone            string
	City             string
	BirthDate        time.Time `gorm:"type:date"`
	Language         string
	CreatedAt        time.Time `gorm:"autoCreateTime:false"`
	SMSConsent       bool      `gorm:"column:sms_consent"`
	EmailConsent     bool
	ConsentUpdatedAt time.Time
}

func (customerRow) TableName() string { return "customers" }

type customerEventRow struct {
	ID         int64 `gorm:"primaryKey"`
	CustomerID int64
	Type       string
	OccurredAt time.Time
	// Amount numeric(12,2) metin olarak yazilir ("149.90"): kurus kaybi olmaz.
	Amount *string
}

func (customerEventRow) TableName() string { return "customer_events" }

type campaignRow struct {
	ID                 int64 `gorm:"primaryKey"`
	Name               string
	CreatedBy          int64
	Creator            userRow   `gorm:"foreignKey:CreatedBy"`
	CreatedAt          time.Time `gorm:"autoCreateTime:false"`
	UpdatedAt          time.Time `gorm:"autoUpdateTime:false"`
	Version            int
	Channels           textArray
	Brief              string
	Segment            jsonb
	Unmapped           jsonb
	SegmentDescription string
	Audience           jsonb
	Contents           []contentRow `gorm:"foreignKey:CampaignID"`
	ContentErrors      jsonb
	ContentStale       bool
	ABTest             bool `gorm:"column:ab_test"`
	Status             string
	SubmittedAt        *time.Time
	ScheduledAt        *time.Time
	ApprovedBy         *int64
	ApprovedAt         *time.Time
	ApprovedSnapshot   jsonb
	RejectedBy         *int64
	RejectionReason    *string
	StartedAt          *time.Time
	StoppedBy          *int64
	StoppedAt          *time.Time
	CompletedAt        *time.Time
}

func (campaignRow) TableName() string { return "campaigns" }

func (r campaignRow) domain() (domain.Campaign, error) {
	c := domain.Campaign{
		ID: r.ID, Name: r.Name, CreatedBy: r.CreatedBy, CreatedByName: r.Creator.Name,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version,
		Channels: []string(r.Channels), Brief: r.Brief,
		Segment: r.Segment.raw(), Unmapped: r.Unmapped.raw(), SegmentDescription: r.SegmentDescription,
		Contents: make([]domain.Content, 0, len(r.Contents)), ContentErrors: r.ContentErrors.raw(),
		ContentStale: r.ContentStale, ABTest: r.ABTest, Status: r.Status, SubmittedAt: r.SubmittedAt,
		ApprovedBy: r.ApprovedBy, ApprovedAt: r.ApprovedAt, RejectedBy: r.RejectedBy,
		RejectionReason: r.RejectionReason, ScheduledAt: r.ScheduledAt, StartedAt: r.StartedAt,
		StoppedAt: r.StoppedAt, CompletedAt: r.CompletedAt,
	}
	for _, ct := range r.Contents {
		c.Contents = append(c.Contents, domain.Content{Language: ct.Language, Variant: ct.Variant,
			SMSBody: ct.SMSBody, EmailSubject: ct.EmailSubject, EmailBody: ct.EmailBody})
	}
	if r.Audience != nil {
		var a domain.Audience
		if err := json.Unmarshal(r.Audience, &a); err != nil {
			return domain.Campaign{}, fmt.Errorf("audience okunamadi: %w", err)
		}
		c.Audience = &a
	}
	return c, nil
}

type contentRow struct {
	CampaignID   int64   `gorm:"primaryKey"`
	Language     string  `gorm:"primaryKey"`
	Variant      string  `gorm:"primaryKey"`
	SMSBody      *string `gorm:"column:sms_body"`
	EmailSubject *string
	EmailBody    *string
}

func (contentRow) TableName() string { return "campaign_contents" }

type campaignEventRow struct {
	ID         int64 `gorm:"primaryKey"`
	CampaignID int64
	ActorID    *int64
	Actor      *userRow `gorm:"foreignKey:ActorID"`
	Type       string
	Payload    jsonb
	CreatedAt  time.Time `gorm:"autoCreateTime:false"`
}

func (campaignEventRow) TableName() string { return "campaign_events" }

type generationRow struct {
	ID               int64 `gorm:"primaryKey"`
	CampaignID       int64
	Kind             string
	Attempt          int
	LLMMode          string `gorm:"column:llm_mode"`
	ModelRequested   string
	ModelActual      string
	PromptVersion    string
	Input            jsonb
	RawOutput        string
	StopReason       string
	ValidationStatus string
	ValidationErrors jsonb
	InputTokens      int
	OutputTokens     int
	LatencyMs        int64
	CreatedAt        time.Time `gorm:"autoCreateTime:false"`
}

func (generationRow) TableName() string { return "llm_generations" }

type deliveryRow struct {
	ID                string `gorm:"primaryKey;default:gen_random_uuid()"`
	CampaignID        int64
	CustomerID        int64
	Channel           string
	Recipient         string
	RenderedSubject   *string
	RenderedBody      string
	Variant           string
	Status            string
	Attempts          int
	RateLimitedWaitMs int64
	NextAttemptAt     time.Time
	LockedUntil       *time.Time
	ClaimID           *string
	LastErrorCode     *string
	LastError         *string
	ProviderMessageID *string
	SentAt            *time.Time
	CreatedAt         time.Time `gorm:"autoCreateTime:false"`
	UpdatedAt         time.Time `gorm:"autoUpdateTime:false"`
}

func (deliveryRow) TableName() string { return "deliveries" }

type channelStatusRow struct {
	Channel          string `gorm:"primaryKey"`
	PausedUntil      *time.Time
	Last429At        *time.Time `gorm:"column:last_429_at"`
	LastRetryAfterMs *int64
	RescheduledCount int64
	UpdatedAt        *time.Time `gorm:"autoUpdateTime:false"`
}

func (channelStatusRow) TableName() string { return "channel_status" }

// jsonb bir jsonb kolonudur. Bos deger SQL NULL olarak yazilir; NULL okununca nil.
type jsonb json.RawMessage

func (j jsonb) Value() (driver.Value, error) {
	if len(j) == 0 {
		return nil, nil
	}
	return string(j), nil
}

func (j *jsonb) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*j = nil
	case []byte:
		*j = append(jsonb(nil), v...)
	case string:
		*j = jsonb(v)
	default:
		return fmt.Errorf("jsonb: %T okunamaz", src)
	}
	return nil
}

func (j jsonb) raw() json.RawMessage {
	if j == nil {
		return nil
	}
	return json.RawMessage(j)
}

// jsonValue v'yi jsonb olarak yazilacak hale getirir.
func jsonValue(v any) (jsonb, error) {
	b, err := json.Marshal(v)
	return jsonb(b), err
}

// textArray bir text[] kolonudur. Bos dizi '{}' olarak yazilir (NULL degil).
type textArray []string

func (a textArray) Value() (driver.Value, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range a {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

func (a *textArray) Scan(src any) error {
	var out []string
	if err := pgtype.NewMap().SQLScanner(&out).Scan(src); err != nil {
		return fmt.Errorf("text[] okunamadi: %w", err)
	}
	*a = out
	return nil
}

// notFound GORM'un kayit yok hatasini repository'nin ErrNotFound'una cevirir.
func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
