package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// AudienceStore derlenmis bir segmentin kitlesini kanal basina sayar.
type AudienceStore interface {
	// Count "sms" ve "email" icin eligible / excluded_no_consent doner.
	Count(ctx context.Context, q segment.Query) (map[string]domain.ChannelCount, error)
}

type audienceStore struct{ pool *pgxpool.Pool }

func NewAudienceStore(pool *pgxpool.Pool) AudienceStore { return &audienceStore{pool: pool} }

// audienceSQL tek geciste dort sayiyi alir. params CTE'si $1 (as_of) ve $2
// (yerel tarih) tiplerini bildirir: segment birini kullanmasa da Postgres
// parametrenin tipini bilmelidir. CTE sorguda kullanilmaz, calistirilmaz.
const audienceSQL = `WITH params AS (SELECT $1::timestamptz AS as_of, $2::date AS as_of_date)
SELECT count(*) FILTER (WHERE c.sms_consent),
       count(*) FILTER (WHERE NOT c.sms_consent),
       count(*) FILTER (WHERE c.email_consent),
       count(*) FILTER (WHERE NOT c.email_consent)
  FROM customers c
 WHERE `

func (s *audienceStore) Count(ctx context.Context, q segment.Query) (map[string]domain.ChannelCount, error) {
	var sms, email domain.ChannelCount
	err := s.pool.QueryRow(ctx, audienceSQL+q.Where, q.Args...).
		Scan(&sms.Eligible, &sms.ExcludedNoConsent, &email.Eligible, &email.ExcludedNoConsent)
	if err != nil {
		return nil, err
	}
	return map[string]domain.ChannelCount{domain.ChannelSMS: sms, domain.ChannelEmail: email}, nil
}
