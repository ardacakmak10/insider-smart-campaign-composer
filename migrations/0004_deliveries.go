package migrations

import (
	"time"

	"gorm.io/gorm"
)

// Gonderim kuyrugu ve kanal durumu (bolum 6.4, 6.6, 10; D6-D11, D38).
// (campaign_id, customer_id, channel) tekligi ayni alicinin iki kez kuyruga
// girmesini engeller (idempotency).

type delivery0004 struct {
	ID                string     `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
	CampaignID        int64      `gorm:"type:bigint REFERENCES campaigns (id) ON DELETE CASCADE;not null;index:deliveries_campaign_status_idx,priority:1;index:deliveries_sent_idx,priority:1,where:status = 'sent'"`
	CustomerID        int64      `gorm:"type:bigint REFERENCES customers (id) ON DELETE CASCADE;not null"`
	Channel           string     `gorm:"type:text;not null;index:deliveries_pending_idx,priority:1,where:status = 'pending';index:deliveries_in_flight_idx,priority:1,where:status = 'in_flight';index:deliveries_sent_idx,priority:2;check:deliveries_channel_check,channel IN ('sms', 'email')"`
	Recipient         string     `gorm:"type:text;not null"`
	RenderedSubject   *string    `gorm:"type:text"`
	RenderedBody      string     `gorm:"type:text;not null"`
	Status            string     `gorm:"type:text;not null;default:'pending';index:deliveries_campaign_status_idx,priority:2;check:deliveries_status_check,status IN ('pending', 'in_flight', 'sent', 'failed', 'skipped_no_consent', 'cancelled')"`
	Attempts          int        `gorm:"type:integer;not null;default:0"`
	RateLimitedWaitMs int64      `gorm:"type:bigint;not null;default:0"`
	NextAttemptAt     time.Time  `gorm:"type:timestamptz;not null;index:deliveries_pending_idx,priority:2"`
	LockedUntil       *time.Time `gorm:"type:timestamptz;index:deliveries_in_flight_idx,priority:2"`
	ClaimID           *string    `gorm:"type:uuid"`
	LastErrorCode     *string    `gorm:"type:text"`
	LastError         *string    `gorm:"type:text"`
	ProviderMessageID *string    `gorm:"type:text"`
	SentAt            *time.Time `gorm:"type:timestamptz;index:deliveries_sent_idx,priority:3"`
	CreatedAt         time.Time  `gorm:"type:timestamptz;not null"`
	UpdatedAt         time.Time  `gorm:"type:timestamptz;not null"`
}

func (delivery0004) TableName() string { return "deliveries" }

type channelStatus0004 struct {
	Channel          string     `gorm:"type:text;primaryKey;check:channel_status_channel_check,channel IN ('sms', 'email')"`
	PausedUntil      *time.Time `gorm:"type:timestamptz"`
	Last429At        *time.Time `gorm:"column:last_429_at;type:timestamptz"`
	LastRetryAfterMs *int64     `gorm:"type:bigint"`
	RescheduledCount int64      `gorm:"type:bigint;not null;default:0"`
	UpdatedAt        *time.Time `gorm:"type:timestamptz"`
}

func (channelStatus0004) TableName() string { return "channel_status" }

func up0004(tx *gorm.DB) error {
	if err := tx.Migrator().CreateTable(&delivery0004{}, &channelStatus0004{}); err != nil {
		return err
	}
	// Bilesik UNIQUE bir kisittir (index degil): ON CONFLICT ve hata adi
	// deliveries_campaign_id_customer_id_channel_key bunu bekler.
	if err := tx.Exec(`ALTER TABLE deliveries ADD CONSTRAINT deliveries_campaign_id_customer_id_channel_key
		UNIQUE (campaign_id, customer_id, channel)`).Error; err != nil {
		return err
	}
	return tx.Select("Channel").Create(&[]channelStatus0004{{Channel: "sms"}, {Channel: "email"}}).Error
}

func down0004(tx *gorm.DB) error {
	return tx.Migrator().DropTable(&channelStatus0004{}, &delivery0004{})
}
