package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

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
}

// ApproveInput onay ve satir olusturma icin gerekenlerdir.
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

// insertDeliveries kitleyi okur, her secili kanal icin izinli alicilari render
// eder ve satirlari CopyFrom ile yazar. Kanal basina satir sayisini doner.
func insertDeliveries(ctx context.Context, tx pgx.Tx, in ApproveInput) (map[string]int, error) {
	rows, err := tx.Query(ctx, recipientsSQL+in.Audience.Where+` ORDER BY c.id`, in.Audience.Args...)
	if err != nil {
		return nil, err
	}
	var recips []Recipient
	for rows.Next() {
		var id int64
		var phone, email, first, city, lang string
		var smsOK, emailOK bool
		if err := rows.Scan(&id, &phone, &email, &first, &city, &lang, &smsOK, &emailOK); err != nil {
			rows.Close()
			return nil, err
		}
		if smsOK && slices.Contains(in.Channels, domain.ChannelSMS) {
			recips = append(recips, Recipient{CustomerID: id, Channel: domain.ChannelSMS, To: phone, FirstName: first, City: city, Language: lang})
		}
		if emailOK && slices.Contains(in.Channels, domain.ChannelEmail) {
			recips = append(recips, Recipient{CustomerID: id, Channel: domain.ChannelEmail, To: email, FirstName: first, City: city, Language: lang})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	counts := map[string]int{}
	for _, ch := range in.Channels {
		counts[ch] = 0
	}
	out := make([][]any, 0, len(recips))
	for _, r := range recips {
		d, err := in.Render(r)
		if err != nil {
			return nil, err
		}
		counts[d.Channel]++
		out = append(out, []any{in.ID, d.CustomerID, d.Channel, d.To, d.Subject, d.Body,
			domain.DeliveryPending, in.At, in.At, in.At})
	}
	for _, ch := range domain.Channels() {
		if n, ok := counts[ch]; ok && n == 0 {
			return nil, &EmptyAudienceError{Channel: ch}
		}
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"deliveries"},
		[]string{"campaign_id", "customer_id", "channel", "recipient", "rendered_subject", "rendered_body",
			"status", "next_attempt_at", "created_at", "updated_at"},
		pgx.CopyFromRows(out))
	return counts, err
}
