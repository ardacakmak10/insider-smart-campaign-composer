package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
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

type statsStore struct{ db *gorm.DB }

func NewStatsStore(db *gorm.DB) StatsStore { return &statsStore{db: db} }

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
	rows, err := s.db.WithContext(ctx).Raw(`SELECT variant, status, count(*), count(*) FILTER (WHERE attempts > 0)
		FROM deliveries WHERE campaign_id = ? GROUP BY variant, status`, campaignID).Rows()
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
	rows, err := s.db.WithContext(ctx).Raw(`SELECT channel, floor(extract(epoch FROM (CAST(@now AS timestamptz) - sent_at)))::int AS age, count(*)
		FROM deliveries
		WHERE campaign_id = @campaign AND status = 'sent' AND sent_at > CAST(@now AS timestamptz) - interval '60 seconds' AND sent_at <= @now
		GROUP BY 1, 2`, map[string]any{"campaign": campaignID, "now": now}).Rows()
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

	var statuses []channelStatusRow
	if err := s.db.WithContext(ctx).Where("channel IN ?", channels).Find(&statuses).Error; err != nil {
		return nil, err
	}
	for _, st := range statuses {
		i := idx[st.Channel]
		out[i] = ChannelStats{Channel: st.Channel, PerSecond: out[i].PerSecond, PausedUntil: st.PausedUntil,
			Last429At: st.Last429At, RescheduledCount: st.RescheduledCount}
		if st.LastRetryAfterMs != nil {
			out[i].LastRetryAfterMs = *st.LastRetryAfterMs
		}
	}
	return out, nil
}

func (s *statsStore) recentErrors(ctx context.Context, campaignID int64) ([]RecentError, error) {
	rows, err := s.db.WithContext(ctx).Model(&deliveryRow{}).
		Select("updated_at, channel, recipient, last_error_code, status, attempts, CASE WHEN status = 'pending' THEN next_attempt_at END").
		Where("campaign_id = ? AND last_error_code IS NOT NULL", campaignID).
		Order("updated_at DESC, id").Limit(recentErrorLimit).Rows()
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
