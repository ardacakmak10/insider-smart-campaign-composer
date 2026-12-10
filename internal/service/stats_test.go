package service_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func (e *env) stats() *service.StatsService {
	return service.NewStatsService(e.store, repository.NewStatsStore(e.pool), e.clk, 100)
}

// started is an sms campaign of ayse that mehmet started at campNow.
func (e *env) started(t *testing.T) domain.Campaign {
	t.Helper()
	c := e.approved(t, "ayse")
	c, err := e.svc.Start(context.Background(), e.users["mehmet"], c.ID)
	require.NoError(t, err)
	return c
}

func (e *env) markSent(t *testing.T, campaignID int64, n int, at time.Time) {
	t.Helper()
	_, err := e.pool.Exec(context.Background(), `UPDATE deliveries SET status = 'sent', sent_at = $2 WHERE id IN (
		SELECT id FROM deliveries WHERE campaign_id = $1 AND status = 'pending' ORDER BY id LIMIT $3)`, campaignID, at, n)
	require.NoError(t, err)
}

// Review Focus 1.
func TestStats_PerSecondWindowAndAverage(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	ss := e.stats()

	got, err := ss.Get(context.Background(), c.ID)
	require.NoError(t, err)
	require.Len(t, got.Channels, 1)
	assert.Len(t, got.Channels[0].PerSecond, 60)
	assert.Zero(t, got.Channels[0].AvgPerSec, "just started: no division by zero")
	assert.Equal(t, 100, got.Channels[0].LimitPerSec)

	e.clk.Advance(10 * time.Second)
	e.markSent(t, c.ID, 3, campNow.Add(5*time.Second))
	got, err = ss.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.InDelta(t, 0.3, got.Channels[0].AvgPerSec, 1e-9, "3 sent over the 10 s since start")
	assert.Equal(t, 3, got.Sent)
	assert.Equal(t, got.Total-3, got.Queued)
	assert.Equal(t, domain.StatusSending, got.Status)
	require.NotNil(t, got.StartedAt)
	assert.Nil(t, got.EndedAt)

	e.clk.Advance(2 * time.Minute)
	got, err = ss.Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Zero(t, got.Channels[0].AvgPerSec, "nothing in the last 60 s")
}

// Review Focus 4.
func TestStats_RecentErrorsMasked(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	var id, raw string
	require.NoError(t, e.pool.QueryRow(context.Background(), `UPDATE deliveries SET status = 'failed', attempts = 1,
		last_error_code = 'http_400', updated_at = $2 WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY id LIMIT 1) RETURNING id, recipient`,
		c.ID, campNow).Scan(&id, &raw))

	got, err := e.stats().Get(context.Background(), c.ID)
	require.NoError(t, err)
	require.Len(t, got.RecentErrors, 1)
	assert.Equal(t, domain.MaskPhone(raw), got.RecentErrors[0].To)
	assert.Equal(t, "http_400", got.RecentErrors[0].Code)
	assert.Equal(t, 1, got.Failed)
	b, err := json.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(b), raw)
}

func TestStats_NotFound(t *testing.T) {
	e := newEnv(t, nil)
	_, err := e.stats().Get(context.Background(), 999)
	assert.ErrorIs(t, err, service.ErrNotFound)
}

func TestStats_EndedAtFromStop(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	e.clk.Advance(time.Minute)
	_, err := e.svc.Stop(context.Background(), e.users["mehmet"], c.ID)
	require.NoError(t, err)

	got, err := e.stats().Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusStopped, got.Status)
	require.NotNil(t, got.EndedAt)
	assert.True(t, got.EndedAt.Equal(campNow.Add(time.Minute)))
	assert.Equal(t, got.Total, got.Cancelled)
}

// Final review, Important 2: the current partial second must not push the average above the rate.
func TestStats_AverageUsesFractionalElapsed(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	e.clk.Advance(1500 * time.Millisecond)
	e.markSent(t, c.ID, 3, campNow.Add(time.Second))
	got, err := e.stats().Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.InDelta(t, 2.0, got.Channels[0].AvgPerSec, 1e-9, "3 sent over 1.5 s")
}

// A/B acikken varyant tablosu A, B sirasiyla gelir; Queued gonderilmemis (pending + in_flight) satirlardir (D67).
func TestStats_ByVariant(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	c = e.setState(t, c, func(c *domain.Campaign) { c.ABTest = true })
	ctx := context.Background()
	_, err := e.pool.Exec(ctx, `UPDATE deliveries SET variant = 'B' WHERE campaign_id = $1 AND id IN (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY id LIMIT 2)`, c.ID)
	require.NoError(t, err)
	_, err = e.pool.Exec(ctx, `UPDATE deliveries SET status = 'failed' WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 AND variant = 'B' ORDER BY id LIMIT 1)`, c.ID)
	require.NoError(t, err)
	var total int
	require.NoError(t, e.pool.QueryRow(ctx, `SELECT count(*) FROM deliveries WHERE campaign_id = $1`, c.ID).Scan(&total))

	st, err := e.stats().Get(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, []domain.VariantStats{
		{Variant: "A", Queued: total - 2},
		{Variant: "B", Failed: 1, Queued: 1},
	}, st.ByVariant)
}

func TestStats_ByVariantEmptyWhenABOff(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	st, err := e.stats().Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.NotNil(t, st.ByVariant)
	assert.Empty(t, st.ByVariant)
}

// D76: teslimi belirsiz satirlar ayri sayilir; kuyrukta ya da basarisizda gorunmez.
func TestStats_CountsUnknownSeparately(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	_, err := e.pool.Exec(context.Background(), `UPDATE deliveries SET status = 'unknown', last_error_code = 'timeout'
		WHERE id = (SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY id LIMIT 1)`, c.ID)
	require.NoError(t, err)
	got, err := e.stats().Get(context.Background(), c.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, got.Unknown)
	assert.Equal(t, 0, got.Failed)
	assert.Equal(t, got.Total-1, got.Queued)
}

// Plan 17 final review: varyant tablosu teslimi belirsiz satirlari da sayar; satirlar
// varyantin toplamini tutar (D76).
func TestStats_ByVariantCountsUnknown(t *testing.T) {
	e := newEnv(t, nil)
	c := e.started(t)
	c = e.setState(t, c, func(c *domain.Campaign) { c.ABTest = true })
	_, err := e.pool.Exec(context.Background(), `UPDATE deliveries SET status = 'unknown', last_error_code = 'timeout'
		WHERE id = (SELECT id FROM deliveries WHERE campaign_id = $1 AND variant = 'A' ORDER BY id LIMIT 1)`, c.ID)
	require.NoError(t, err)
	st, err := e.stats().Get(context.Background(), c.ID)
	require.NoError(t, err)
	require.NotEmpty(t, st.ByVariant)
	assert.Equal(t, 1, st.ByVariant[0].Unknown)
}
