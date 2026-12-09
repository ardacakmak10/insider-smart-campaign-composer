package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// setRow updates the n-th (by id) delivery of the campaign with the given SET clause.
func setRow(t *testing.T, pool *pgxpool.Pool, campaignID int64, n int, set string, args ...any) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `UPDATE deliveries SET `+set+` WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY id OFFSET $2 LIMIT 1)`,
		append([]any{campaignID, n}, args...)...)
	require.NoError(t, err)
}

func TestStats_CountsByStatus(t *testing.T) {
	pool := migratedDB(t)
	_, c := sending(t, pool, 5)
	setRow(t, pool, c.ID, 0, `status = 'sent', sent_at = $3`, t0)
	setRow(t, pool, c.ID, 1, `status = 'sent', sent_at = $3`, t0)
	setRow(t, pool, c.ID, 2, `status = 'failed', attempts = 1`)
	setRow(t, pool, c.ID, 3, `attempts = 1`)

	st, err := repository.NewStatsStore(pool).Stats(context.Background(), c.ID, []string{"sms"}, t0)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"sent": 2, "failed": 1, "pending": 2}, st.Counts)
	assert.Equal(t, 1, st.Retrying)
}

func TestStats_PerSecondWindow(t *testing.T) {
	pool := migratedDB(t)
	_, c := sending(t, pool, 4)
	now := t0.Add(time.Hour)
	setRow(t, pool, c.ID, 0, `status = 'sent', sent_at = $3`, now.Add(-time.Second))
	setRow(t, pool, c.ID, 1, `status = 'sent', sent_at = $3`, now.Add(-1500*time.Millisecond))
	setRow(t, pool, c.ID, 2, `status = 'sent', sent_at = $3`, now.Add(-59*time.Second))
	setRow(t, pool, c.ID, 3, `status = 'sent', sent_at = $3`, now.Add(-61*time.Second))

	st, err := repository.NewStatsStore(pool).Stats(context.Background(), c.ID, []string{"sms"}, now)
	require.NoError(t, err)
	require.Len(t, st.Channels, 1)
	ps := st.Channels[0].PerSecond
	require.Len(t, ps, 60)
	assert.Equal(t, 2, ps[58], "both sent 1 to 2 seconds ago")
	assert.Equal(t, 1, ps[0], "59 seconds ago is the oldest bucket")
	sum := 0
	for _, n := range ps {
		sum += n
	}
	assert.Equal(t, 3, sum, "61 seconds ago is outside the window")
}

func TestStats_ChannelStatusIncluded(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	_, c := sending(t, pool, 1)
	until := t0.Add(3 * time.Second)
	require.NoError(t, repository.NewDeliveryStore(pool).Pause429(ctx, domain.ChannelSMS, until, 3000, t0))

	st, err := repository.NewStatsStore(pool).Stats(ctx, c.ID, []string{"sms"}, t0)
	require.NoError(t, err)
	require.Len(t, st.Channels, 1, "only the campaign's channels")
	ch := st.Channels[0]
	assert.Equal(t, "sms", ch.Channel)
	require.NotNil(t, ch.PausedUntil)
	assert.True(t, ch.PausedUntil.Equal(until))
	require.NotNil(t, ch.Last429At)
	assert.Equal(t, int64(3000), ch.LastRetryAfterMs)
	assert.Equal(t, int64(1), ch.RescheduledCount)
}

func TestStats_RecentErrorsNewestFirst(t *testing.T) {
	pool := migratedDB(t)
	_, c := sending(t, pool, 3)
	setRow(t, pool, c.ID, 0, `status = 'failed', attempts = 1, last_error_code = 'http_400', updated_at = $3`, t0)
	setRow(t, pool, c.ID, 1, `attempts = 2, last_error_code = 'http_503', next_attempt_at = $3, updated_at = $4`,
		t0.Add(4*time.Second), t0.Add(time.Second))

	st, err := repository.NewStatsStore(pool).Stats(context.Background(), c.ID, []string{"sms"}, t0)
	require.NoError(t, err)
	require.Len(t, st.RecentErrors, 2)
	e := st.RecentErrors[0]
	assert.Equal(t, "http_503", e.Code)
	assert.Equal(t, "pending", e.Status)
	assert.Equal(t, 2, e.Attempts)
	assert.Equal(t, "sms", e.Channel)
	assert.NotEmpty(t, e.To)
	require.NotNil(t, e.NextAttemptAt)
	assert.True(t, e.At.Equal(t0.Add(time.Second)))
	assert.Equal(t, "http_400", st.RecentErrors[1].Code)
}

// Varyant x durum sayimi (D67).
func TestStats_ByVariant(t *testing.T) {
	pool := migratedDB(t)
	_, c := sending(t, pool, 5)
	setRow(t, pool, c.ID, 0, `status = 'sent', sent_at = $3`, t0)
	setRow(t, pool, c.ID, 1, `status = 'failed'`)
	setRow(t, pool, c.ID, 2, `variant = 'B', status = 'sent', sent_at = $3`, t0)
	setRow(t, pool, c.ID, 3, `variant = 'B'`)

	st, err := repository.NewStatsStore(pool).Stats(context.Background(), c.ID, []string{"sms"}, t0)
	require.NoError(t, err)
	assert.Equal(t, map[string]map[string]int{
		"A": {"sent": 1, "failed": 1, "pending": 1},
		"B": {"sent": 1, "pending": 1},
	}, st.ByVariant)
	assert.Equal(t, map[string]int{"sent": 2, "failed": 1, "pending": 2}, st.Counts)
}
