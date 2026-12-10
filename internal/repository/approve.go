package repository

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// Recipient onay anindaki kitlede, bir kanalda izni olan bir alicidir.
// To kanalin adresidir: sms icin telefon, email icin e-posta.
type Recipient struct {
	CustomerID int64
	Channel    string
	To         string
	FirstName  string
	City       string
	Language   string
}

// NewDelivery render edilmis bir gonderim satiridir. Subject yalnizca email'de doludur.
type NewDelivery struct {
	CustomerID int64
	Channel    string
	To         string
	Subject    *string
	Body       string
	// Variant alicinin aldigi varyanttir; bossa A (D67).
	Variant string
}

// ApproveInput onay ve satir olusturma icin gerekenlerdir.
// SMSSummary SMS'in en kotu durumdaki parca sayisi (dil basina, varyantlarin
// en yuksegi) ve render edilen metinlerin kesin toplam parca sayisidir (D74).
// Total, Render cagrildikca (insertDeliveries icinde) service tarafindan doldurulur;
// payload Render'dan sonra yazildigi icin son degeri tasir.
type SMSSummary struct {
	PartsByLanguage map[string]int `json:"parts_by_language"`
	Total           int            `json:"total"`
}

type ApproveInput struct {
	ID      int64
	Actor   int64
	Version int
	At      time.Time
	// Channels kampanyanin secili kanallaridir (D32).
	Channels []string
	// Audience onay anindaki kitledir (as_of = At).
	Audience segment.Query
	// Render her izinli alici icin bir kez cagrilir; hata donerse tx geri alinir.
	// Render kurali service'tedir (content.Render); repository yalnizca yazar.
	Render func(Recipient) (NewDelivery, error)
	// Languages ve Variants gonderimde kullanilan icerik satirlaridir; snapshot
	// yalnizca bunlari alir (D67).
	Languages []string
	Variants  []string
	// SMS onay olayina yazilan SMS parca ozetidir (D74); SMS kanali yoksa nil.
	SMS *SMSSummary
}

// ErrEmptyAudience secili bir kanalda izinli alici olmadiginda doner.
var ErrEmptyAudience = errors.New("secili kanalda izinli alici yok")

// EmptyAudienceError hangi kanalin bos oldugunu tasir; errors.Is(err, ErrEmptyAudience).
type EmptyAudienceError struct{ Channel string }

func (e *EmptyAudienceError) Error() string {
	return fmt.Sprintf("%s: %s", e.Channel, ErrEmptyAudience)
}
func (e *EmptyAudienceError) Unwrap() error { return ErrEmptyAudience }

// recipientsSQL audienceSQL ile ayni params kalibini kullanir: $1 as_of, $2 yerel tarih.
const recipientsSQL = `WITH params AS (SELECT $1::timestamptz AS as_of, $2::date AS as_of_date)
SELECT c.id, c.phone, c.email, c.first_name, c.city, c.language, c.sms_consent, c.email_consent
  FROM customers c
 WHERE `

// deliveryBatch onayda tek INSERT'teki gonderim satiri sayisidir: 11 kolonla
// 11.000 parametre, Postgres'in 65.535 sinirinin altinda.
const deliveryBatch = 1000

// insertDeliveries kitleyi okur, her secili kanal icin izinli alicilari render
// eder ve satirlari GORM CreateInBatches ile yazar. Kanal basina ve varyant
// basina satir sayisini doner.
func insertDeliveries(tx *gorm.DB, in ApproveInput) (map[string]int, map[string]int, error) {
	rows, err := tx.Raw(recipientsSQL+in.Audience.Where+` ORDER BY c.id`, in.Audience.Args...).Rows()
	if err != nil {
		return nil, nil, err
	}
	var recips []Recipient
	for rows.Next() {
		var id int64
		var phone, email, first, city, lang string
		var smsOK, emailOK bool
		if err := rows.Scan(&id, &phone, &email, &first, &city, &lang, &smsOK, &emailOK); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		if smsOK && slices.Contains(in.Channels, domain.ChannelSMS) {
			recips = append(recips, Recipient{CustomerID: id, Channel: domain.ChannelSMS, To: phone, FirstName: first, City: city, Language: lang})
		}
		if emailOK && slices.Contains(in.Channels, domain.ChannelEmail) {
			recips = append(recips, Recipient{CustomerID: id, Channel: domain.ChannelEmail, To: email, FirstName: first, City: city, Language: lang})
		}
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	counts, variants := map[string]int{}, map[string]int{}
	for _, v := range in.Variants {
		variants[v] = 0
	}
	for _, ch := range in.Channels {
		counts[ch] = 0
	}
	out := make([]deliveryRow, 0, len(recips))
	for _, r := range recips {
		d, err := in.Render(r)
		if err != nil {
			return nil, nil, err
		}
		if d.Variant == "" {
			d.Variant = domain.VariantA
		}
		counts[d.Channel]++
		variants[d.Variant]++
		out = append(out, deliveryRow{CampaignID: in.ID, CustomerID: d.CustomerID, Channel: d.Channel,
			Recipient: d.To, RenderedSubject: d.Subject, RenderedBody: d.Body, Variant: d.Variant,
			Status: domain.DeliveryPending, NextAttemptAt: in.At, CreatedAt: in.At, UpdatedAt: in.At})
	}
	for _, ch := range domain.Channels() {
		if n, ok := counts[ch]; ok && n == 0 {
			return nil, nil, &EmptyAudienceError{Channel: ch}
		}
	}
	if len(out) == 0 {
		return counts, variants, nil
	}
	err = tx.Select("CampaignID", "CustomerID", "Channel", "Recipient", "RenderedSubject", "RenderedBody",
		"Variant", "Status", "NextAttemptAt", "CreatedAt", "UpdatedAt").
		CreateInBatches(out, deliveryBatch).Error
	return counts, variants, err
}
