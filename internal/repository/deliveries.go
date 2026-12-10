package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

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

type deliveryStore struct{ db *gorm.DB }

func NewDeliveryStore(db *gorm.DB) DeliveryStore { return &deliveryStore{db: db} }

// claimableSQL claim edilebilir satirlari secer: @channel kanal, @now su an,
// @limit en fazla satir. consent ifadesi musterinin o kanaldaki iznidir;
// cagiran onu ya da tersini ister.
const claimableSQL = `SELECT d.id FROM deliveries d
	JOIN campaigns k ON k.id = d.campaign_id
	 AND (k.status = 'sending' OR (k.status IN ('stopped', 'paused') AND d.status = 'in_flight'))
	JOIN customers c ON c.id = d.customer_id
	WHERE d.channel = @channel
	  AND ((d.status = 'pending' AND d.next_attempt_at <= @now)
	    OR (d.status = 'in_flight' AND d.locked_until < @now))
	  AND (CASE WHEN d.channel = 'sms' THEN c.sms_consent ELSE c.email_consent END) = %s
	ORDER BY d.next_attempt_at, d.id
	LIMIT @limit
	FOR UPDATE OF d SKIP LOCKED`

// lockHeldSQL: @pid surecinin bu veritabaninda @channel kanalinin dispatch
// lock'unu tuttugu. bigint advisory lock pg_locks'ta classid (ust 32 bit) ve
// objid (alt 32 bit) olarak gorunur; objsubid 1'dir.
const lockHeldSQL = `SELECT EXISTS (SELECT 1 FROM pg_locks
	WHERE locktype = 'advisory' AND granted AND pid = @pid AND objsubid = 1
	  AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
	  AND classid = ((hashtext('dispatch:' || @channel)::bigint >> 32) & 4294967295)::oid
	  AND objid = (hashtext('dispatch:' || @channel)::bigint & 4294967295)::oid)`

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
// Atlama, kiralama ve kontrol ayni transaction'dadir: SKIP LOCKED'in kilitledigi
// satirlar commit'e kadar baska bir claimer'a gorunmez.
func (s *deliveryStore) claim(ctx context.Context, holder uint32, channel string, now time.Time, lease time.Duration, n int) ([]Claimed, int, error) {
	var out []Claimed
	var skipped int
	args := map[string]any{"channel": channel, "now": now, "limit": n, "until": now.Add(lease), "pid": int64(holder)}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if holder != 0 {
			var held bool
			if err := tx.Raw(lockHeldSQL, args).Row().Scan(&held); err != nil {
				return err
			}
			if !held {
				return nil
			}
		}
		// Onaydan sonra iznini geri ceken musteriye mesaj gitmez (D7).
		res := tx.Exec(`UPDATE deliveries SET status = 'skipped_no_consent', locked_until = NULL, last_error_code = NULL,
			updated_at = @now WHERE id IN (`+claimableWithoutConsent+`)`, args)
		if res.Error != nil {
			return res.Error
		}
		skipped = int(res.RowsAffected)
		return tx.Raw(`UPDATE deliveries SET status = 'in_flight', locked_until = @until,
				attempts = attempts + 1, claim_id = gen_random_uuid(), updated_at = @now
			WHERE id IN (`+claimableWithConsent+`)
			RETURNING id::text AS id, claim_id::text AS claim_id, campaign_id, channel, recipient AS "to",
				rendered_subject AS subject, rendered_body AS body, attempts, rate_limited_wait_ms`, args).
			Scan(&out).Error
	})
	return out, skipped, err
}

// Izni olan satirlar claim edilir, izni geri cekilmis olanlar atlanir.
var (
	claimableWithConsent    = strings.Replace(claimableSQL, "%s", "true", 1)
	claimableWithoutConsent = strings.Replace(claimableSQL, "%s", "false", 1)
)

// settle sonucu yalnizca lease sahibi yazar: kosul id, claim_id ve in_flight.
func (s *deliveryStore) settle(ctx context.Context, id, claimID string, set map[string]any) (bool, error) {
	res := s.db.WithContext(ctx).Model(&deliveryRow{}).
		Where("id = ? AND claim_id = ? AND status = ?", id, claimID, domain.DeliveryInFlight).
		Updates(set)
	return res.RowsAffected == 1, res.Error
}

func (s *deliveryStore) MarkSent(ctx context.Context, id, claimID, messageID string, now time.Time) (bool, error) {
	return s.settle(ctx, id, claimID, map[string]any{"status": domain.DeliverySent, "provider_message_id": messageID,
		"sent_at": now, "locked_until": nil, "last_error_code": nil, "last_error": nil, "updated_at": now})
}

// requeueStatus tekrar denenecek satirin yeni durumudur: kampanya durdurulduysa
// satir kuyruga donmez, iptal edilir (durdurulmus kampanyanin pending satiri
// hic claim edilmez, D22).
var requeueStatus = gorm.Expr(`CASE WHEN EXISTS (SELECT 1 FROM campaigns k
	WHERE k.id = deliveries.campaign_id AND k.status = 'stopped') THEN 'cancelled' ELSE 'pending' END`)

func (s *deliveryStore) MarkRetry(ctx context.Context, id, claimID string, next time.Time, code, msg string, now time.Time) (bool, error) {
	return s.settle(ctx, id, claimID, map[string]any{"status": requeueStatus, "next_attempt_at": next,
		"locked_until": nil, "last_error_code": code, "last_error": msg, "updated_at": now})
}

func (s *deliveryStore) MarkFailed(ctx context.Context, id, claimID, code, msg string, now time.Time) (bool, error) {
	return s.settle(ctx, id, claimID, map[string]any{"status": domain.DeliveryFailed, "locked_until": nil,
		"last_error_code": code, "last_error": msg, "updated_at": now})
}

func (s *deliveryStore) MarkUnknown(ctx context.Context, id, claimID, code, msg string, now time.Time) (bool, error) {
	return s.settle(ctx, id, claimID, map[string]any{"status": domain.DeliveryUnknown, "locked_until": nil,
		"last_error_code": code, "last_error": msg, "updated_at": now})
}

func (s *deliveryStore) Reschedule429(ctx context.Context, id, claimID string, next time.Time, waitMs int64, now time.Time) (bool, error) {
	return s.settle(ctx, id, claimID, map[string]any{"status": requeueStatus, "next_attempt_at": next,
		"locked_until": nil, "attempts": gorm.Expr("attempts - 1"),
		"rate_limited_wait_ms": gorm.Expr("rate_limited_wait_ms + ?", waitMs),
		"last_error_code":      "http_429", "last_error": "saglayici hiz siniri", "updated_at": now})
}

func (s *deliveryStore) Pause429(ctx context.Context, channel string, until time.Time, retryAfterMs int64, now time.Time) error {
	return s.db.WithContext(ctx).Model(&channelStatusRow{}).Where("channel = ?", channel).
		Updates(map[string]any{"paused_until": until, "last_429_at": now, "last_retry_after_ms": retryAfterMs,
			"rescheduled_count": gorm.Expr("rescheduled_count + 1"), "updated_at": now}).Error
}

func (s *deliveryStore) PausedUntil(ctx context.Context, channel string) (time.Time, error) {
	var row channelStatusRow
	if err := s.db.WithContext(ctx).Where("channel = ?", channel).Take(&row).Error; err != nil {
		return time.Time{}, err
	}
	if row.PausedUntil == nil {
		return time.Time{}, nil
	}
	return *row.PausedUntil, nil
}

func (s *deliveryStore) CompleteFinished(ctx context.Context, now time.Time) ([]int64, error) {
	ids := []int64{}
	err := s.db.WithContext(ctx).Raw(`WITH done AS (
			UPDATE campaigns k SET status = 'completed', completed_at = @now, version = version + 1, updated_at = @now
			WHERE k.status IN ('sending', 'paused') AND NOT EXISTS (
				SELECT 1 FROM deliveries d WHERE d.campaign_id = k.id AND d.status IN ('pending', 'in_flight'))
			RETURNING k.id
		), ev AS (
			INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
			SELECT id, NULL, 'completed', '{}', @now FROM done
		)
		SELECT id FROM done ORDER BY id`, map[string]any{"now": now}).Scan(&ids).Error
	return ids, err
}

func (s *deliveryStore) StartDue(ctx context.Context, now time.Time) ([]int64, error) {
	var ids []int64
	err := s.db.WithContext(ctx).Raw(`WITH due AS (
			UPDATE campaigns SET status = 'sending', started_at = @now, version = version + 1, updated_at = @now
			WHERE status = 'scheduled' AND scheduled_at <= @now
			RETURNING id
		), ev AS (
			INSERT INTO campaign_events (campaign_id, actor_id, type, payload, created_at)
			SELECT id, NULL, 'started', '{}', @now FROM due
		)
		SELECT id FROM due ORDER BY id`, map[string]any{"now": now}).Scan(&ids).Error
	return ids, err
}

func (s *deliveryStore) QueueStats(ctx context.Context, now time.Time) (map[string]QueueStat, error) {
	out := map[string]QueueStat{}
	for _, ch := range domain.Channels() {
		out[ch] = QueueStat{}
	}
	var rows []struct {
		Channel string
		Depth   int
		Oldest  time.Time
	}
	err := s.db.WithContext(ctx).Table("deliveries d").
		Select("d.channel, count(*) AS depth, min(d.next_attempt_at) AS oldest").
		Joins("JOIN campaigns k ON k.id = d.campaign_id AND k.status = ?", domain.StatusSending).
		Where("d.status = ? AND d.next_attempt_at <= ?", domain.DeliveryPending, now).
		Group("d.channel").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.Channel] = QueueStat{Depth: r.Depth, OldestAge: max(now.Sub(r.Oldest), 0)}
	}
	return out, nil
}
