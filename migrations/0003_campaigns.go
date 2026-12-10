package migrations

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

// Kampanyalar, olay gunlugu ve LLM cagri kayitlari (bolum 6.3, 7).

type campaign0003 struct {
	ID                 int64           `gorm:"type:bigint GENERATED ALWAYS AS IDENTITY;primaryKey;autoIncrement:false"`
	Name               string          `gorm:"type:text;not null;default:''"`
	CreatedBy          int64           `gorm:"type:bigint REFERENCES users (id);not null"`
	CreatedAt          time.Time       `gorm:"type:timestamptz;not null"`
	UpdatedAt          time.Time       `gorm:"type:timestamptz;not null;index:campaigns_status_updated_idx,priority:2,sort:desc"`
	Version            int             `gorm:"type:integer;not null;default:1"`
	Channels           []string        `gorm:"type:text[];not null;check:campaigns_channels_check,array_ndims(channels) = 1 AND cardinality(channels) >= 1 AND channels <@ ARRAY['sms', 'email']::text[]"`
	Brief              string          `gorm:"type:text;not null;default:''"`
	Segment            json.RawMessage `gorm:"type:jsonb"`
	Unmapped           json.RawMessage `gorm:"type:jsonb;not null;default:'[]'"`
	SegmentDescription string          `gorm:"type:text;not null;default:''"`
	Audience           json.RawMessage `gorm:"type:jsonb"`
	SMSBody            *string         `gorm:"column:sms_body;type:text"`
	EmailSubject       *string         `gorm:"type:text"`
	EmailBody          *string         `gorm:"type:text"`
	ContentErrors      json.RawMessage `gorm:"type:jsonb"`
	ContentStale       bool            `gorm:"type:boolean;not null;default:false"`
	Status             string          `gorm:"type:text;not null;default:'draft';index:campaigns_status_updated_idx,priority:1;check:campaigns_status_check,status IN ('draft', 'pending_approval', 'approved', 'rejected', 'scheduled', 'sending', 'stopped', 'completed')"`
	SubmittedAt        *time.Time      `gorm:"type:timestamptz"`
	ScheduledAt        *time.Time      `gorm:"type:timestamptz"`
	ApprovedBy         *int64          `gorm:"type:bigint REFERENCES users (id)"`
	ApprovedAt         *time.Time      `gorm:"type:timestamptz"`
	ApprovedSnapshot   json.RawMessage `gorm:"type:jsonb"`
	RejectedBy         *int64          `gorm:"type:bigint REFERENCES users (id)"`
	RejectionReason    *string         `gorm:"type:text"`
	StartedAt          *time.Time      `gorm:"type:timestamptz"`
	StoppedBy          *int64          `gorm:"type:bigint REFERENCES users (id)"`
	StoppedAt          *time.Time      `gorm:"type:timestamptz"`
	CompletedAt        *time.Time      `gorm:"type:timestamptz"`
}

func (campaign0003) TableName() string { return "campaigns" }

type campaignEvent0003 struct {
	ID         int64           `gorm:"type:bigint GENERATED ALWAYS AS IDENTITY;primaryKey;autoIncrement:false;index:campaign_events_campaign_idx,priority:2"`
	CampaignID int64           `gorm:"type:bigint REFERENCES campaigns (id) ON DELETE CASCADE;not null;index:campaign_events_campaign_idx,priority:1"`
	ActorID    *int64          `gorm:"type:bigint REFERENCES users (id)"`
	Type       string          `gorm:"type:text;not null;check:campaign_events_type_check,type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed')"`
	Payload    json.RawMessage `gorm:"type:jsonb;not null;default:'{}'"`
	CreatedAt  time.Time       `gorm:"type:timestamptz;not null"`
}

func (campaignEvent0003) TableName() string { return "campaign_events" }

type llmGeneration0003 struct {
	ID               int64           `gorm:"type:bigint GENERATED ALWAYS AS IDENTITY;primaryKey;autoIncrement:false;index:llm_generations_campaign_idx,priority:2"`
	CampaignID       int64           `gorm:"type:bigint REFERENCES campaigns (id) ON DELETE CASCADE;not null;index:llm_generations_campaign_idx,priority:1"`
	Kind             string          `gorm:"type:text;not null;check:llm_generations_kind_check,kind IN ('segment', 'content')"`
	Attempt          int             `gorm:"type:integer;not null;check:llm_generations_attempt_check,attempt >= 1"`
	LLMMode          string          `gorm:"column:llm_mode;type:text;not null;check:llm_generations_llm_mode_check,llm_mode IN ('mock', 'anthropic')"`
	ModelRequested   string          `gorm:"type:text;not null"`
	ModelActual      string          `gorm:"type:text;not null"`
	PromptVersion    string          `gorm:"type:text;not null"`
	Input            json.RawMessage `gorm:"type:jsonb;not null"`
	RawOutput        string          `gorm:"type:text;not null"`
	StopReason       string          `gorm:"type:text;not null"`
	ValidationStatus string          `gorm:"type:text;not null;check:llm_generations_validation_status_check,validation_status IN ('valid', 'invalid', 'refused', 'error')"`
	ValidationErrors json.RawMessage `gorm:"type:jsonb"`
	InputTokens      int             `gorm:"type:integer;not null"`
	OutputTokens     int             `gorm:"type:integer;not null"`
	LatencyMs        int             `gorm:"type:integer;not null"`
	CreatedAt        time.Time       `gorm:"type:timestamptz;not null"`
}

func (llmGeneration0003) TableName() string { return "llm_generations" }

func up0003(tx *gorm.DB) error {
	return tx.Migrator().CreateTable(&campaign0003{}, &campaignEvent0003{}, &llmGeneration0003{})
}

func down0003(tx *gorm.DB) error {
	return tx.Migrator().DropTable(&llmGeneration0003{}, &campaignEvent0003{}, &campaign0003{})
}
