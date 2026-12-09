package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StatsWindow canli grafigin kapsadigi saniye sayisidir.
const StatsWindow = 60

// recentErrorLimit son hatalar listesinin en fazla uzunlugudur.
const recentErrorLimit = 20

// ChannelStats bir kanalin son 60 sn'si ve 429 durumudur (D38).
type ChannelStats struct {
	Channel string
	// PerSecond uzunlugu StatsWindow'dur; [0] en eski saniye, son eleman su anki saniye.
	PerSecond        []int
	PausedUntil      *time.Time
	Last429At        *time.Time
	LastRetryAfterMs int64
	RescheduledCount int64
}

// RecentError hatasi olan bir gonderim satirinin son halidir (D39). To ham
// alicidir; service maskeler.
type RecentError struct {
	At            time.Time
	Channel       string
	To            string
	Code          string
	Status        string
	Attempts      int
	NextAttemptAt *time.Time
}

// Stats bir kampanyanin dashboard ozetinin ham halidir.
type Stats struct {
	// Counts deliveries durumu -> satir sayisi; olmayan durum anahtar olarak yer almaz.
	Counts map[string]int
	// Retrying attempts > 0 olan pending satirlardir.
	Retrying int
	// ByVariant varyant -> durum -> satir sayisi (D67).
	ByVariant    map[string]map[string]int
	Channels     []ChannelStats
	RecentErrors []RecentError
}

// StatsStore dashboard ozetini okur. Yalnizca okur.
type StatsStore interface {
	// Stats channels sirasiyla kanal satirlari doner; son hatalar en yeni once, en fazla 20.
	Stats(ctx context.Context, campaignID int64, channels []string, now time.Time) (Stats, error)
}

type statsStore struct{ pool *pgxpool.Pool }

func NewStatsStore(pool *pgxpool.Pool) StatsStore { return &statsStore{pool: pool} }

func (s *statsStore) Stats(ctx context.Context, campaignID int64, channels []string, now time.Time) (Stats, error) {
	out := Stats{Counts: map[string]int{}, ByVariant: map[string]map[string]int{}}
	if err := s.counts(ctx, campaignID, &out); err != nil {
		return Stats{}, err
	}
	var err error
	if out.Channels, err = s.channels(ctx, campaignID, channels, now); err != nil {
		return Stats{}, err
	}
	if out.RecentErrors, err = s.recentErrors(ctx, campaignID); err != nil {
		return Stats{}, err
	}
	return out, nil
}

func (s *statsStore) counts(ctx context.Context, campaignID int64, out *Stats) error {
	rows, err := s.pool.Query(ctx, `SELECT variant, status, count(*), count(*) FILTER (WHERE attempts > 0)
		FROM deliveries WHERE campaign_id = $1 GROUP BY variant, status`, campaignID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var variant, status string
		var n, retried int
		if err := rows.Scan(&variant, &status, &n, &retried); err != nil {
			return err
		}
		out.Counts[status] += n
		if status == "pending" {
			out.Retrying += retried
		}
		if out.ByVariant[variant] == nil {
			out.ByVariant[variant] = map[string]int{}
		}
		out.ByVariant[variant][status] = n
	}
	return rows.Err()
}

func (s *statsStore) channels(ctx context.Context, campaignID int64, channels []string, now time.Time) ([]ChannelStats, error) {
	out := make([]ChannelStats, len(channels))
	idx := map[string]int{}
	for i, ch := range channels {
		out[i] = ChannelStats{Channel: ch, PerSecond: make([]int, StatsWindow)}
		idx[ch] = i
	}
	// age: kac tam saniye once gonderildi (0..59). deliveries_sent_idx kullanilir.
	rows, err := s.pool.Query(ctx, `SELECT channel, floor(extract(epoch FROM ($2::timestamptz - sent_at)))::int AS age, count(*)
		FROM deliveries
		WHERE campaign_id = $1 AND status = 'sent' AND sent_at > $2::timestamptz - interval '60 seconds' AND sent_at <= $2
		GROUP BY 1, 2`, campaignID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ch string
		var age, n int
		if err := rows.Scan(&ch, &age, &n); err != nil {
			return nil, err
		}
		if i, ok := idx[ch]; ok && age >= 0 && age < StatsWindow {
			out[i].PerSecond[StatsWindow-1-age] += n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.pool.Query(ctx, `SELECT channel, paused_until, last_429_at, coalesce(last_retry_after_ms, 0), rescheduled_count
		FROM channel_status WHERE channel = ANY($1)`, channels)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ch string
		var c ChannelStats
		if err := rows.Scan(&ch, &c.PausedUntil, &c.Last429At, &c.LastRetryAfterMs, &c.RescheduledCount); err != nil {
			return nil, err
		}
		i := idx[ch]
		c.Channel, c.PerSecond = ch, out[i].PerSecond
		out[i] = c
	}
	return out, rows.Err()
}

func (s *statsStore) recentErrors(ctx context.Context, campaignID int64) ([]RecentError, error) {
	rows, err := s.pool.Query(ctx, `SELECT updated_at, channel, recipient, last_error_code, status, attempts,
		CASE WHEN status = 'pending' THEN next_attempt_at END
		FROM deliveries WHERE campaign_id = $1 AND last_error_code IS NOT NULL
		ORDER BY updated_at DESC, id LIMIT $2`, campaignID, recentErrorLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentError{}
	for rows.Next() {
		var e RecentError
		if err := rows.Scan(&e.At, &e.Channel, &e.To, &e.Code, &e.Status, &e.Attempts, &e.NextAttemptAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
