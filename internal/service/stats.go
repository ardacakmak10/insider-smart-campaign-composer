package service

import (
	"context"
	"errors"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// StatsService kampanya dashboard ozetini uretir. Okuma yetkisi girisli herkestir (D21).
type StatsService struct {
	campaigns  repository.CampaignStore
	store      repository.StatsStore
	clk        clock.Clock
	ratePerSec int
}

func NewStatsService(campaigns repository.CampaignStore, store repository.StatsStore, clk clock.Clock, ratePerSec int) *StatsService {
	return &StatsService{campaigns: campaigns, store: store, clk: clk, ratePerSec: ratePerSec}
}

// Get kampanyanin guncel ozetini doner; kampanya yoksa ErrNotFound.
func (s *StatsService) Get(ctx context.Context, id int64) (domain.CampaignStats, error) {
	c, err := s.campaigns.Get(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.CampaignStats{}, ErrNotFound
	}
	if err != nil {
		return domain.CampaignStats{}, err
	}
	now := s.clk.Now()
	st, err := s.store.Stats(ctx, id, c.Channels, now)
	if err != nil {
		return domain.CampaignStats{}, err
	}
	out := domain.CampaignStats{
		CampaignID: id, Status: c.Status, AsOf: now, StartedAt: c.StartedAt, EndedAt: c.CompletedAt,
		Sent: st.Counts["sent"], Retrying: st.Retrying, Queued: st.Counts["pending"] - st.Retrying,
		InFlight: st.Counts["in_flight"], Failed: st.Counts["failed"],
		SkippedNoConsent: st.Counts["skipped_no_consent"], Cancelled: st.Counts["cancelled"],
		Unknown:  st.Counts["unknown"],
		Channels: make([]domain.ChannelStats, 0, len(st.Channels)), RecentErrors: make([]domain.RecentError, 0, len(st.RecentErrors)),
		ByVariant: []domain.VariantStats{},
	}
	if c.ABTest {
		for _, v := range c.Variants() {
			n := st.ByVariant[v]
			out.ByVariant = append(out.ByVariant, domain.VariantStats{Variant: v, Sent: n["sent"], Failed: n["failed"],
				Queued: n["pending"] + n["in_flight"], Unknown: n["unknown"]})
		}
	}
	if out.EndedAt == nil {
		out.EndedAt = c.StoppedAt
	}
	for _, n := range st.Counts {
		out.Total += n
	}
	window := windowSeconds(c.StartedAt, now)
	for _, ch := range st.Channels {
		sum := 0
		for _, n := range ch.PerSecond {
			sum += n
		}
		avg := 0.0
		if window > 0 {
			avg = float64(sum) / window
		}
		out.Channels = append(out.Channels, domain.ChannelStats{
			Channel: ch.Channel, PerSecond: ch.PerSecond, AvgPerSec: avg, LimitPerSec: s.ratePerSec,
			PausedUntil: ch.PausedUntil, Last429At: ch.Last429At,
			LastRetryAfterMs: ch.LastRetryAfterMs, RescheduledCount: ch.RescheduledCount,
		})
	}
	for _, e := range st.RecentErrors {
		out.RecentErrors = append(out.RecentErrors, domain.RecentError{
			At: e.At, Channel: e.Channel, To: maskRecipient(e.Channel, e.To), Code: e.Code,
			Status: e.Status, Attempts: e.Attempts, NextAttemptAt: e.NextAttemptAt,
		})
	}
	return out, nil
}

// windowSeconds ortalamanin paydasidir: baslangictan beri gecen sure (kesirli), en
// fazla 60 sn. Pay suren saniyedeki gonderimleri de icerdigi icin payda da kesirli olur;
// ilk saniyede paydanin 1'den kucuk olmasi ortalamayi sisirmesin diye en az 1'dir.
func windowSeconds(started *time.Time, now time.Time) float64 {
	if started == nil || !now.After(*started) {
		return 0
	}
	return min(max(now.Sub(*started).Seconds(), 1), repository.StatsWindow)
}

func maskRecipient(channel, to string) string {
	if channel == domain.ChannelEmail {
		return domain.MaskEmail(to)
	}
	return domain.MaskPhone(to)
}
