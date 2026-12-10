package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// DemoStore yalnizca demo komutlarinin (scc demo ...) yazdigi degisikliklerdir.
// HTTP ucu yoktur.
type DemoStore interface {
	// WithdrawConsent kampanyada hala pending satiri olan en fazla count musterinin,
	// o satirin kanalindaki iznini kaldirir (consent_updated_at = at). Musteri id
	// sirasiyla secilir; donen: etkilenen musteri sayisi.
	WithdrawConsent(ctx context.Context, campaignID int64, count int, at time.Time) (int, error)
}

type demoStore struct{ db *gorm.DB }

func NewDemoStore(db *gorm.DB) DemoStore { return &demoStore{db: db} }

func (s *demoStore) WithdrawConsent(ctx context.Context, campaignID int64, count int, at time.Time) (int, error) {
	res := s.db.WithContext(ctx).Exec(`
		WITH picked AS (
			SELECT DISTINCT d.customer_id
			  FROM deliveries d JOIN customers c ON c.id = d.customer_id
			 WHERE d.campaign_id = @campaign AND d.status = 'pending'
			   AND ((d.channel = 'sms' AND c.sms_consent) OR (d.channel = 'email' AND c.email_consent))
			 ORDER BY d.customer_id
			 LIMIT @count
		), chans AS (
			SELECT d.customer_id,
			       bool_or(d.channel = 'sms')   AS sms,
			       bool_or(d.channel = 'email') AS email
			  FROM deliveries d JOIN picked p ON p.customer_id = d.customer_id
			 WHERE d.campaign_id = @campaign AND d.status = 'pending'
			 GROUP BY d.customer_id
		)
		UPDATE customers c
		   SET sms_consent        = c.sms_consent AND NOT ch.sms,
		       email_consent      = c.email_consent AND NOT ch.email,
		       consent_updated_at = @at
		  FROM chans ch
		 WHERE c.id = ch.customer_id`,
		map[string]any{"campaign": campaignID, "count": count, "at": at})
	return int(res.RowsAffected), res.Error
}
