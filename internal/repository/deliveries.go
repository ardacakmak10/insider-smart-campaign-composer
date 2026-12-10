package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// Claimed bir dispatcher'in lease ile aldigi gonderim satiridir. ID
// idempotency key'idir; ClaimID sonucu yazma hakkidir (D7).
type Claimed struct {
	ID                string
	ClaimID           string
	CampaignID        int64
	Channel           string
	To                string
	Subject           *string
	Body              string
	Attempts          int
	RateLimitedWaitMs int64
}

// QueueStat bir kanalin kuyruk durumudur: zamani gelmis pending satir
// sayisi ve en eskisinin bekleme suresi (D28).
type QueueStat struct {
	Depth     int
	OldestAge time.Duration
}

// DeliveryStore gonderim kuyrugudur (D6, D7). Zaman her zaman parametredir (D27).
type DeliveryStore interface {
	// Claim tek transaction'dir. Once claim edilebilir olup izni geri
	// cekilmis satirlar (en fazla n) skipped_no_consent olur; sonra en fazla n
	// satir in_flight yapilir (lease = now + lease, attempts + 1, yeni
	// claim_id). Claim edilebilir: kanal channel, kampanya sending (durdurulmus
	// kampanyada yalnizca lease'i dolmus in_flight satirlar: sonucu yazilamamis
	// olanlar ayni idempotency key ile tamamlanir, D22), musterinin
	// o kanalda izni var ve (pending ve next_attempt_at <= now) ya da
	// (in_flight ve locked_until < now). Satirlar FOR UPDATE SKIP LOCKED ile
	// alinir: iki claimer ayni satiri almaz.
	Claim(ctx context.Context, channel string, now time.Time, lease time.Duration, n int) (rows []Claimed, skipped int, err error)
	// ClaimHeld Claim'dir; ek olarak ayni transaction'da holder surecinin
	// kanalin advisory lock'unu hala tuttugunu dogrular. Tutmuyorsa (baglanti
	// koptu, lock baska worker'a gecti) hicbir sey yapmadan bos doner (D9).
	// Dispatcher her zaman bunu kullanir; Claim testler ve araclar icindir.
	ClaimHeld(ctx context.Context, holder uint32, channel string, now time.Time, lease time.Duration, n int) (rows []Claimed, skipped int, err error)
	// Sonuc yazanlarin hepsi WHERE id AND claim_id AND status = in_flight
	// kosuludur; eslesme yoksa false doner ve hicbir sey yazilmaz. MarkRetry ve
	// Reschedule429 kampanya durdurulduysa satiri pending yerine cancelled yapar.
	MarkSent(ctx context.Context, id, claimID, messageID string, now time.Time) (bool, error)
	MarkRetry(ctx context.Context, id, claimID string, next time.Time, code, msg string, now time.Time) (bool, error)
	MarkFailed(ctx context.Context, id, claimID, code, msg string, now time.Time) (bool, error)
	// MarkUnknown teslimi belirsiz yazar (D76): son denemede de zaman asimi.
	MarkUnknown(ctx context.Context, id, claimID, code, msg string, now time.Time) (bool, error)
	// Reschedule429 satiri next'te tekrar denenmek uzere birakir; deneme
	// sayilmaz (attempts - 1) ve rate_limited_wait_ms waitMs kadar artar (D10).
	Reschedule429(ctx context.Context, id, claimID string, next time.Time, waitMs int64, now time.Time) (bool, error)
	// Pause429 kanalin 429 bilgisini yazar (D38). Yalnizca lock sahibi cagirir.
	Pause429(ctx context.Context, channel string, until time.Time, retryAfterMs int64, now time.Time) error
	// PausedUntil kanalin yazili 429 duraklamasinin bitisidir; hic yoksa sifir zaman.
	// Lock'u devralan dispatcher onceki sahibin duraklamasina uyar.
	PausedUntil(ctx context.Context, channel string) (time.Time, error)
	// CompleteFinished pending ya da in_flight satiri kalmayan sending ya da
	// paused kampanyalari completed yapar (D65) ve her biri icin actor'suz completed olayi
	// yazar. Tamamlanan kampanya id'lerini doner.
	CompleteFinished(ctx context.Context, now time.Time) ([]int64, error)
	// StartDue scheduled_at'i gelmis scheduled kampanyalari sending yapar ve her biri
	// icin actor'suz started olayi yazar (D44, D57). Baslayan id'leri doner.
	StartDue(ctx context.Context, now time.Time) ([]int64, error)
	// QueueStats her kanal icin zamani gelmis pending satirlari sayar.
	QueueStats(ctx context.Context, now time.Time) (map[string]QueueStat, error)
}

type deliveryStore struct{ pool *pgxpool.Pool }

func NewDeliveryStore(pool *pgxpool.Pool) DeliveryStore { return &deliveryStore{pool: pool} }

// claimableSQL claim edilebilir satirlari secer. $1 kanal, $2 now, $3 limit.
// consent ifadesi musterinin o kanaldaki iznidir; cagiran onu ya da tersini ister.
const claimableSQL = `SELECT d.id FROM deliveries d
	JOIN campaigns k ON k.id = d.campaign_id
	 AND (k.status = 'sending' OR (k.status IN ('stopped', 'paused') AND d.status = 'in_flight'))
	JOIN customers c ON c.id = d.customer_id
	WHERE d.channel = $1
	  AND ((d.status = 'pending' AND d.next_attempt_at <= $2)
	    OR (d.status = 'in_flight' AND d.locked_until < $2))
	  AND (CASE WHEN d.channel = 'sms' THEN c.sms_consent ELSE c.email_consent END) = %s
	ORDER BY d.next_attempt_at, d.id
	LIMIT $3
	FOR UPDATE OF d SKIP LOCKED`

// lockHeldSQL: $1 surecinin bu veritabaninda $2 kanalinin dispatch lock'unu
// tuttugu. bigint advisory lock pg_locks'ta classid (ust 32 bit) ve objid
// (alt 32 bit) olarak gorunur; objsubid 1'dir.
const lockHeldSQL = `SELECT EXISTS (SELECT 1 FROM pg_locks
	WHERE locktype = 'advisory' AND granted AND pid = $1 AND objsubid = 1
	  AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
	  AND classid = ((hashtext('dispatch:' || $2)::bigint >> 32) & 4294967295)::oid
	  AND objid = (hashtext('dispatch:' || $2)::bigint & 4294967295)::oid)`

func (s *deliveryStore) Claim(ctx context.Context, channel string, now time.Time, lease time.Duration, n int) ([]Claimed, int, error) {
	return s.claim(ctx, 0, channel, now, lease, n)
}

func (s *deliveryStore) ClaimHeld(ctx context.Context, holder uint32, channel string, now time.Time, lease time.Duration, n int) ([]Claimed, int, error) {
	if holder == 0 {
		return nil, 0, errors.New("ClaimHeld: lock sahibi yok")
	}
	return s.claim(ctx, holder, channel, now, lease, n)
}

// claim holder 0 degilse once lock'un hala onda oldugunu dogrular. Kontrol ile
// commit arasindaki pencere milisaniyelerdir; Alive kontrolunun 1 sn'si degil.
func (s *deliveryStore) claim(ctx context.Context, holder uint32, channel string, now time.Time, lease time.Duration, n int) ([]Claimed, int, error) {
	var out []Claimed
	var skipped int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if holder != 0 {
			var held bool
			if err := tx.QueryRow(ctx, lockHeldSQL, int64(holder), channel).Scan(&held); err != nil {
				return err
			}
			if !held {
				return nil
			}
		}
		// Onaydan sonra iznini geri ceken musteriye mesaj gitmez (D7).
		tag, err := tx.Exec(ctx, `UPDATE deliveries SET status = 'skipped_no_consent', locked_until = NULL, last_error_code = NULL, updated_at = $2
			WHERE id IN (`+claimableWithoutConsent+`)`, channel, now, n)
		if err != nil {
			return err
		}
		skipped = int(tag.RowsAffected())
		rows, err := tx.Query(ctx, `UPDATE deliveries SET status = 'in_flight', locked_until = $4,
				attempts = attempts + 1, claim_id = gen_random_uuid(), updated_at = $2
			WHERE id IN (`+claimableWithConsent+`)
			RETURNING id::text, claim_id::text, campaign_id, channel, recipient, rendered_subject, rendered_body,
				attempts, rate_limited_wait_ms`, channel, now, n, now.Add(lease))
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Claimed, error) {
			var c Claimed
			err := r.Scan(&c.ID, &c.ClaimID, &c.CampaignID, &c.Channel, &c.To, &c.Subject, &c.Body,
				&c.Attempts, &c.RateLimitedWaitMs)
			return c, err
		})
		return err
	})
	return out, skipped, err
}

// Izni olan satirlar claim edilir, izni geri cekilmis olanlar atlanir.
var (
	claimableWithConsent    = strings.Replace(claimableSQL, "%s", "true", 1)
	claimableWithoutConsent = strings.Replace(claimableSQL, "%s", "false", 1)
)

// settle sonucu yalnizca lease sahibi yazar.
func (s *deliveryStore) settle(ctx context.Context, set string, args ...any) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE deliveries SET `+set+`
		WHERE id = $1 AND claim_id = $2 AND status = 'in_flight'`, args...)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

func (s *deliveryStore) MarkSent(ctx context.Context, id, claimID, messageID string, now time.Time) (bool, error) {
	return s.settle(ctx, `status = 'sent', provider_message_id = $3, sent_at = $4, locked_until = NULL,
		last_error_code = NULL, last_error = NULL, updated_at = $4`, id, claimID, messageID, now)
}

// requeueStatus tekrar denenecek satirin yeni durumudur: kampanya durdurulduysa
// satir kuyruga donmez, iptal edilir (durdurulmus kampanyanin pending satiri
// hic claim edilmez, D22).
const requeueStatus = `CASE WHEN EXISTS (SELECT 1 FROM campaigns k
	WHERE k.id = deliveries.campaign_id AND k.status = 'stopped') THEN 'cancelled' ELSE 'pending' END`

func (s *deliveryStore) MarkRetry(ctx context.Context, id, claimID string, next time.Time, code, msg string, now time.Time) (bool, error) {
	return s.settle(ctx, `status = `+requeueStatus+`, next_attempt_at = $3, locked_until = NULL,
		last_error_code = $4, last_error = $5, updated_at = $6`, id, claimID, next, code, msg, now)
}

func (s *deliveryStore) MarkFailed(ctx context.Context, id, claimID, code, msg string, now time.Time) (bool, error) {
	return s.settle(ctx, `status = 'failed', locked_until = NULL,
		last_error_code = $3, last_error = $4, updated_at = $5`, id, claimID, code, msg, now)
}

func (s *deliveryStore) MarkUnknown(ctx context.Context, id, claimID, code, msg string, now time.Time) (bool, error) {
	return s.settle(ctx, `status = 'unknown', locked_until = NULL,
		last_error_code = $3, last_error = $4, updated_at = $5`, id, claimID, code, msg, now)
}

func (s *deliveryStore) Reschedule429(ctx context.Context, id, claimID string, next time.Time, waitMs int64, now time.Time) (bool, error) {
	return s.settle(ctx, `status = `+requeueStatus+`, next_attempt_at = $3, locked_until = NULL,
		attempts = attempts - 1, rate_limited_wait_ms = rate_limited_wait_ms + $4,
		last_error_code = 'http_429', last_error = 'saglayici hiz siniri', updated_at = $5`,
		id, claimID, next, waitMs, now)
}

func (s *deliveryStore) Pause429(ctx context.Context, channel string, until time.Time, retryAfterMs int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE channel_status SET paused_until = $2, last_429_at = $4,
		last_retry_after_ms = $3, rescheduled_count = rescheduled_count + 1, updated_at = $4
		WHERE channel = $1`, channel, until, retryAfterMs, now)
	return err
}

func (s *deliveryStore) PausedUntil(ctx context.Context, channel string) (time.Time, error) {
	var until *time.Time
	if err := s.pool.QueryRow(ctx, `SELECT paused_until FROM channel_status WHERE channel = $1`, channel).Scan(&until); err != nil {
		return time.Time{}, err
	}
	if until == nil {
		return time.Time{}, nil
	}
	return *until, nil
}

func (s *deliveryStore) CompleteFinished(ctx context.Context, now time.Time) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `WITH done AS (
			UPDATE campaigns k SET status = 'completed', completed_at = $1, version = version + 1, updated_at = $1
			WHERE k.status IN ('sending', 'paused') AND NOT EXISTS (
				SELECT 1 FROM deliveries d WHERE d.campaign_id = k.id AND d.status IN ('pending', 'in_flight'))
			RETURNING k.id
		), ev AS (
			INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
			SELECT id, NULL, 'completed', '{}', $1 FROM done
		)
		SELECT id FROM done ORDER BY id`, now)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

func (s *deliveryStore) StartDue(ctx context.Context, now time.Time) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `WITH due AS (
			UPDATE campaigns SET status = 'sending', started_at = $1, version = version + 1, updated_at = $1
			WHERE status = 'scheduled' AND scheduled_at <= $1
			RETURNING id
		), ev AS (
			INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
			SELECT id, NULL, 'started', '{}', $1 FROM due
		)
		SELECT id FROM due ORDER BY id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *deliveryStore) QueueStats(ctx context.Context, now time.Time) (map[string]QueueStat, error) {
	out := map[string]QueueStat{}
	for _, ch := range domain.Channels() {
		out[ch] = QueueStat{}
	}
	rows, err := s.pool.Query(ctx, `SELECT d.channel, count(*), min(d.next_attempt_at)
		FROM deliveries d JOIN campaigns k ON k.id = d.campaign_id AND k.status = 'sending'
		WHERE d.status = 'pending' AND d.next_attempt_at <= $1
		GROUP BY d.channel`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ch string
		var n int
		var oldest time.Time
		if err := rows.Scan(&ch, &n, &oldest); err != nil {
			return nil, err
		}
		out[ch] = QueueStat{Depth: n, OldestAge: max(now.Sub(oldest), 0)}
	}
	return out, rows.Err()
}
