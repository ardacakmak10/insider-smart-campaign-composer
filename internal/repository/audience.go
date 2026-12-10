package repository

import (
	"context"

	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/content"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// AudienceStore derlenmis bir segmentin kitlesini kanal basina sayar.
type AudienceStore interface {
	// Count "sms" ve "email" icin eligible / excluded_no_consent doner.
	Count(ctx context.Context, q segment.Query) (map[string]domain.ChannelCount, error)
	// PlaceholderLengths segmentteki musterilerin en uzun ad ve sehir
	// degerlerinin rune sayisini doner (D20). Izinden bagimsizdir: limit
	// kontrolu icin ust sinir yeter. Kimse yoksa ikisi de 0.
	PlaceholderLengths(ctx context.Context, q segment.Query) (content.Lengths, error)
}

type audienceStore struct{ db *gorm.DB }

func NewAudienceStore(db *gorm.DB) AudienceStore { return &audienceStore{db: db} }

// audienceSQL tek geciste her dil icin dort sayiyi alir; sonuna segmentin
// WHERE'i ve audienceGroupBy eklenir. Yer tutucular segment derleyicisinin
// $n bicimindedir; GORM Raw bunlari ve q.Args'i oldugu gibi surucuye gecirir.
// params CTE'si $1 (as_of) ve $2
// (yerel tarih) tiplerini bildirir: segment birini kullanmasa da Postgres
// parametrenin tipini bilmelidir. CTE sorguda kullanilmaz, calistirilmaz.
const audienceSQL = `WITH params AS (SELECT $1::timestamptz AS as_of, $2::date AS as_of_date)
SELECT c.language,
       count(*) FILTER (WHERE c.sms_consent),
       count(*) FILTER (WHERE NOT c.sms_consent),
       count(*) FILTER (WHERE c.email_consent),
       count(*) FILTER (WHERE NOT c.email_consent)
  FROM customers c
 WHERE `

const audienceGroupBy = ` GROUP BY c.language`

func (s *audienceStore) Count(ctx context.Context, q segment.Query) (map[string]domain.ChannelCount, error) {
	var sms, email domain.ChannelCount
	rows, err := s.db.WithContext(ctx).Raw(audienceSQL+q.Where+audienceGroupBy, q.Args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	add := func(cc *domain.ChannelCount, lang string, eligible, excluded int) {
		cc.Eligible += eligible
		cc.ExcludedNoConsent += excluded
		if eligible > 0 {
			if cc.ByLanguage == nil {
				cc.ByLanguage = map[string]int{}
			}
			cc.ByLanguage[lang] = eligible
		}
	}
	for rows.Next() {
		var lang string
		var smsOK, smsNo, emailOK, emailNo int
		if err := rows.Scan(&lang, &smsOK, &smsNo, &emailOK, &emailNo); err != nil {
			return nil, err
		}
		add(&sms, lang, smsOK, smsNo)
		add(&email, lang, emailOK, emailNo)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return map[string]domain.ChannelCount{domain.ChannelSMS: sms, domain.ChannelEmail: email}, nil
}

// placeholderLengthsSQL audienceSQL ile ayni params kalibini kullanir.
// char_length karakter sayar (UTF-8 veritabaninda rune), byte degil.
const placeholderLengthsSQL = `WITH params AS (SELECT $1::timestamptz AS as_of, $2::date AS as_of_date)
SELECT coalesce(max(char_length(c.first_name)), 0),
       coalesce(max(char_length(c.city)), 0)
  FROM customers c
 WHERE `

func (s *audienceStore) PlaceholderLengths(ctx context.Context, q segment.Query) (content.Lengths, error) {
	var l content.Lengths
	err := s.db.WithContext(ctx).Raw(placeholderLengthsSQL+q.Where, q.Args...).Row().Scan(&l.FirstName, &l.City)
	return l, err
}
