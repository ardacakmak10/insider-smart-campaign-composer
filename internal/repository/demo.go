package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DemoStore yalnizca demo komutlarinin (scc demo ...) yazdigi degisikliklerdir.
// HTTP ucu yoktur.
type DemoStore interface {
	// WithdrawConsent kampanyada hala pending satiri olan en fazla count musterinin,
	// o satirin kanalindaki iznini kaldirir (consent_updated_at = at). Musteri id
	// sirasiyla secilir; donen: etkilenen musteri sayisi.
	WithdrawConsent(ctx context.Context, campaignID int64, count int, at time.Time) (int, error)
}

type demoStore struct{ pool *pgxpool.Pool }

func NewDemoStore(pool *pgxpool.Pool) DemoStore { return &demoStore{pool: pool} }

func (s *demoStore) WithdrawConsent(ctx context.Context, campaignID int64, count int, at time.Time) (int, error) {
	tag, err := s.pool.Exec(ctx, `
		WITH picked AS (
			SELECT DISTINCT d.customer_id
			  FROM deliveries d JOIN customers c ON c.id = d.customer_id
			 WHERE d.campaign_id = $1 AND d.status = 'pending'
			   AND ((d.channel = 'sms' AND c.sms_consent) OR (d.channel = 'email' AND c.email_consent))
			 ORDER BY d.customer_id
			 LIMIT $2
		), chans AS (
			SELECT d.customer_id,
			       bool_or(d.channel = 'sms')   AS sms,
			       bool_or(d.channel = 'email') AS email
			  FROM deliveries d JOIN picked p ON p.customer_id = d.customer_id
			 WHERE d.campaign_id = $1 AND d.status = 'pending'
			 GROUP BY d.customer_id
		)
		UPDATE customers c
		   SET sms_consent        = c.sms_consent AND NOT ch.sms,
		       email_consent      = c.email_consent AND NOT ch.email,
		       consent_updated_at = $3
		  FROM chans ch
		 WHERE c.id = ch.customer_id`, campaignID, count, at)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}
