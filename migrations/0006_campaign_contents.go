package migrations

import (
	"gorm.io/gorm"
)

// Dile (ve sonra A/B varyantina) gore icerik (D66): kampanya basina (dil, varyant)
// satiri. Mevcut icerik (tr, A) olarak kopyalanir, eski sutunlar dusurulur.

type campaignContent0006 struct {
	CampaignID   int64   `gorm:"type:bigint REFERENCES campaigns (id) ON DELETE CASCADE;primaryKey;not null"`
	Language     string  `gorm:"type:text;primaryKey;not null;check:campaign_contents_language_check,language IN ('tr', 'en')"`
	Variant      string  `gorm:"type:text;primaryKey;not null;check:campaign_contents_variant_check,variant IN ('A', 'B')"`
	SMSBody      *string `gorm:"column:sms_body;type:text"`
	EmailSubject *string `gorm:"type:text"`
	EmailBody    *string `gorm:"type:text"`
}

func (campaignContent0006) TableName() string { return "campaign_contents" }

// contentColumns0006 0006 oncesi campaigns tablosundaki icerik sutunlaridir.
type contentColumns0006 struct {
	SMSBody      *string `gorm:"column:sms_body;type:text"`
	EmailSubject *string `gorm:"type:text"`
	EmailBody    *string `gorm:"type:text"`
}

func (contentColumns0006) TableName() string { return "campaigns" }

var contentColumnNames0006 = []string{"sms_body", "email_subject", "email_body"}

// run, hemen calismis GORM ifadelerinin ilk hatasini doner.
func run(steps ...*gorm.DB) error {
	for _, s := range steps {
		if s.Error != nil {
			return s.Error
		}
	}
	return nil
}

func up0006(tx *gorm.DB) error {
	if err := tx.Migrator().CreateTable(&campaignContent0006{}); err != nil {
		return err
	}
	withContent := tx.Table("campaigns").
		Select("id, 'tr', 'A', sms_body, email_subject, email_body").
		Where("sms_body IS NOT NULL OR email_subject IS NOT NULL OR email_body IS NOT NULL")
	err := run(
		tx.Exec(`INSERT INTO campaign_contents (campaign_id, language, variant, sms_body, email_subject, email_body) ?`, withContent),
		// Icerik hatalarinin alan adlari dil onekiyle yazilir: sms_body -> tr.sms_body.
		tx.Table("campaigns").
			Where("jsonb_typeof(content_errors) = 'array' AND jsonb_array_length(content_errors) > 0").
			Update("content_errors", gorm.Expr(`(
				SELECT jsonb_agg(CASE WHEN coalesce(e->>'field', '') = '' THEN e
				                      ELSE jsonb_set(e, '{field}', to_jsonb('tr.' || (e->>'field'))) END ORDER BY i)
				FROM jsonb_array_elements(content_errors) WITH ORDINALITY AS x(e, i))`)),
		// Onay anlik goruntusu de contents listesine tasinir.
		tx.Table("campaigns").
			Where("approved_snapshot IS NOT NULL").
			Update("approved_snapshot", gorm.Expr(`(approved_snapshot - 'sms_body' - 'email_subject' - 'email_body')
				|| jsonb_build_object('contents', jsonb_build_array(jsonb_build_object(
				    'language', 'tr', 'variant', 'A',
				    'sms_body', approved_snapshot->'sms_body',
				    'email_subject', approved_snapshot->'email_subject',
				    'email_body', approved_snapshot->'email_body')))`)),
	)
	if err != nil {
		return err
	}
	for _, c := range contentColumnNames0006 {
		if err := tx.Migrator().DropColumn(&contentColumns0006{}, c); err != nil {
			return err
		}
	}
	return nil
}

func down0006(tx *gorm.DB) error {
	for _, c := range contentColumnNames0006 {
		if err := tx.Migrator().AddColumn(&contentColumns0006{}, c); err != nil {
			return err
		}
	}
	trA := func(col string) any {
		return tx.Table("campaign_contents AS cc").Select("cc."+col).
			Where("cc.campaign_id = campaigns.id AND cc.language = ? AND cc.variant = ?", "tr", "A")
	}
	err := run(
		tx.Table("campaigns").Where("TRUE").Updates(map[string]any{
			"sms_body":      trA("sms_body"),
			"email_subject": trA("email_subject"),
			"email_body":    trA("email_body"),
		}),
		tx.Table("campaigns").
			Where("jsonb_typeof(content_errors) = 'array' AND jsonb_array_length(content_errors) > 0").
			Update("content_errors", gorm.Expr(`(
				SELECT jsonb_agg(CASE WHEN coalesce(e->>'field', '') LIKE 'tr.%'
				                      THEN jsonb_set(e, '{field}', to_jsonb(substr(e->>'field', 4))) ELSE e END ORDER BY i)
				FROM jsonb_array_elements(content_errors) WITH ORDINALITY AS x(e, i))`)),
		tx.Table("campaigns").
			Where("approved_snapshot IS NOT NULL").
			Update("approved_snapshot", gorm.Expr(`(approved_snapshot - 'contents') || coalesce((
				SELECT jsonb_build_object('sms_body', x->'sms_body', 'email_subject', x->'email_subject', 'email_body', x->'email_body')
				FROM jsonb_array_elements(approved_snapshot->'contents') AS x
				WHERE x->>'language' = 'tr' AND x->>'variant' = 'A'), '{}')`)),
	)
	if err != nil {
		return err
	}
	return tx.Migrator().DropTable(&campaignContent0006{})
}
