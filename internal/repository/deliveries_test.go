package repository_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

const lease = 30 * time.Second

// sending is an sms campaign with n recipients that an approver has started.
func sending(t *testing.T, pool *pgxpool.Pool, n int) (repository.CampaignStore, domain.Campaign) {
	t.Helper()
	store, c, _, approver := approvedCampaign(t, pool, n)
	c, err := store.Start(context.Background(), c.ID, approver, t0)
	require.NoError(t, err)
	return store, c
}

func statusCounts(t *testing.T, pool *pgxpool.Pool, campaignID int64) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, d := range deliveries(t, pool, campaignID) {
		out[d.Status]++
	}
	return out
}

func TestClaim_OnlySendingCampaigns(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c, _, approver := approvedCampaign(t, pool, 2)
	ds := repository.NewDeliveryStore(pool)

	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 10)
	require.NoError(t, err)
	assert.Empty(t, rows, "approved but not started")

	_, err = store.Start(ctx, c.ID, approver, t0)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE campaigns SET status = 'stopped' WHERE id = $1`, c.ID)
	require.NoError(t, err)
	rows, _, err = ds.Claim(ctx, domain.ChannelSMS, t0, lease, 10)
	require.NoError(t, err)
	assert.Empty(t, rows, "stopped")

	rows, _, err = ds.Claim(ctx, domain.ChannelEmail, t0, lease, 10)
	require.NoError(t, err)
	assert.Empty(t, rows)
}

func TestClaim_RespectsNextAttemptAndLimit(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	_, c := sending(t, pool, 5)
	ds := repository.NewDeliveryStore(pool)

	rows, skipped, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 3)
	require.NoError(t, err)
	assert.Zero(t, skipped)
	require.Len(t, rows, 3)
	for _, r := range rows {
		assert.Equal(t, c.ID, r.CampaignID)
		assert.Equal(t, domain.ChannelSMS, r.Channel)
		assert.Equal(t, 1, r.Attempts)
		assert.NotEmpty(t, r.ClaimID)
		assert.NotEmpty(t, r.To)
		assert.Equal(t, "Merhaba Ali", r.Body)
	}
	assert.Equal(t, map[string]int{"in_flight": 3, "pending": 2}, statusCounts(t, pool, c.ID))

	_, err = pool.Exec(ctx, `UPDATE deliveries SET next_attempt_at = $1 WHERE status = 'pending'`, t0.Add(10*time.Second))
	require.NoError(t, err)
	rows, _, err = ds.Claim(ctx, domain.ChannelSMS, t0.Add(time.Second), lease, 10)
	require.NoError(t, err)
	assert.Empty(t, rows, "a retry waits for next_attempt_at; live leases are not taken")
	rows, _, err = ds.Claim(ctx, domain.ChannelSMS, t0.Add(10*time.Second), lease, 10)
	require.NoError(t, err)
	assert.Len(t, rows, 2, "only the two due retries; the three leases are still live")
}

func TestClaim_ExpiredLeaseReclaimedWithNewClaimID(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	sending(t, pool, 1)
	ds := repository.NewDeliveryStore(pool)

	first, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	require.Len(t, first, 1)
	again, _, err := ds.Claim(ctx, domain.ChannelSMS, t0.Add(lease), lease, 1)
	require.NoError(t, err)
	assert.Empty(t, again, "the lease is still held at exactly locked_until")
	again, _, err = ds.Claim(ctx, domain.ChannelSMS, t0.Add(lease+time.Millisecond), lease, 1)
	require.NoError(t, err)
	require.Len(t, again, 1)
	assert.Equal(t, first[0].ID, again[0].ID, "same delivery: same idempotency key")
	assert.NotEqual(t, first[0].ClaimID, again[0].ClaimID)
	assert.Equal(t, 2, again[0].Attempts)
}

func TestClaim_WithdrawnConsentSkipped(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	_, c := sending(t, pool, 3)
	ds := repository.NewDeliveryStore(pool)
	_, err := pool.Exec(ctx, `UPDATE customers SET sms_consent = false, consent_updated_at = $2 WHERE id = (
		SELECT customer_id FROM deliveries WHERE campaign_id = $1 ORDER BY customer_id LIMIT 1)`, c.ID, t0)
	require.NoError(t, err)

	rows, skipped, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 10)
	require.NoError(t, err)
	assert.Equal(t, 1, skipped)
	assert.Len(t, rows, 2)
	assert.Equal(t, map[string]int{"in_flight": 2, "skipped_no_consent": 1}, statusCounts(t, pool, c.ID))
}

// Onceki denemesi hata alan satir atlaninca son hatalarda kalmaz: son hali hata degildir.
func TestClaim_SkippedClearsLastError(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	_, c := sending(t, pool, 1)
	ds := repository.NewDeliveryStore(pool)
	_, err := pool.Exec(ctx, `UPDATE deliveries SET attempts = 1, last_error_code = 'http_503' WHERE campaign_id = $1`, c.ID)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE customers SET sms_consent = false, consent_updated_at = $2 WHERE id IN (
		SELECT customer_id FROM deliveries WHERE campaign_id = $1)`, c.ID, t0)
	require.NoError(t, err)

	_, skipped, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 10)
	require.NoError(t, err)
	require.Equal(t, 1, skipped)
	st, err := repository.NewStatsStore(pool).Stats(ctx, c.ID, []string{domain.ChannelSMS}, t0)
	require.NoError(t, err)
	assert.Empty(t, st.RecentErrors)
}

// D11: two claimers never take the same row.
func TestClaim_TwoConcurrentClaimersDisjoint(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	sending(t, pool, 60)
	ds := repository.NewDeliveryStore(pool)

	var mu sync.Mutex
	var ids []string
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 5 {
				rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 4)
				assert.NoError(t, err)
				mu.Lock()
				for _, r := range rows {
					ids = append(ids, r.ID)
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	for _, id := range ids {
		assert.False(t, seen[id], "claimed twice: %s", id)
		seen[id] = true
	}
	assert.Len(t, ids, 60)
}

// D7: a late result of an expired lease cannot overwrite the new owner's row.
func TestMark_StaleClaimIDLoses(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	_, c := sending(t, pool, 1)
	ds := repository.NewDeliveryStore(pool)

	old, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	fresh, _, err := ds.Claim(ctx, domain.ChannelSMS, t0.Add(time.Minute), lease, 1)
	require.NoError(t, err)
	require.Len(t, fresh, 1)

	ok, err := ds.MarkSent(ctx, old[0].ID, old[0].ClaimID, "m-old", t0.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, ok)
	ok, err = ds.MarkFailed(ctx, old[0].ID, old[0].ClaimID, "http_400", "m", t0.Add(time.Minute))
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Equal(t, map[string]int{"in_flight": 1}, statusCounts(t, pool, c.ID))

	ok, err = ds.MarkSent(ctx, fresh[0].ID, fresh[0].ClaimID, "m-new", t0.Add(2*time.Minute))
	require.NoError(t, err)
	assert.True(t, ok)
	var msgID string
	var sentAt time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT provider_message_id, sent_at FROM deliveries WHERE id = $1`, fresh[0].ID).Scan(&msgID, &sentAt))
	assert.Equal(t, "m-new", msgID)
	assert.True(t, sentAt.Equal(t0.Add(2*time.Minute)))

	ok, err = ds.MarkSent(ctx, fresh[0].ID, fresh[0].ClaimID, "m-new", t0.Add(3*time.Minute))
	require.NoError(t, err)
	assert.False(t, ok, "a settled row is no longer in flight")
}

func TestMarkRetry_BackToPendingWithError(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	sending(t, pool, 1)
	ds := repository.NewDeliveryStore(pool)
	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)

	next := t0.Add(4 * time.Second)
	ok, err := ds.MarkRetry(ctx, rows[0].ID, rows[0].ClaimID, next, "http_503", "saglayici hatasi", t0)
	require.NoError(t, err)
	assert.True(t, ok)
	var status, code string
	var at time.Time
	var attempts int
	require.NoError(t, pool.QueryRow(ctx, `SELECT status, last_error_code, next_attempt_at, attempts FROM deliveries WHERE id = $1`, rows[0].ID).
		Scan(&status, &code, &at, &attempts))
	assert.Equal(t, "pending", status)
	assert.Equal(t, "http_503", code)
	assert.True(t, at.Equal(next))
	assert.Equal(t, 1, attempts)
}

func TestReschedule429_RestoresAttemptsAndAddsWait(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	sending(t, pool, 1)
	ds := repository.NewDeliveryStore(pool)
	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)

	ok, err := ds.Reschedule429(ctx, rows[0].ID, rows[0].ClaimID, t0.Add(3*time.Second), 3000, t0)
	require.NoError(t, err)
	assert.True(t, ok)
	again, _, err := ds.Claim(ctx, domain.ChannelSMS, t0.Add(3*time.Second), lease, 1)
	require.NoError(t, err)
	require.Len(t, again, 1)
	assert.Equal(t, 1, again[0].Attempts, "a 429 does not use up an attempt (D10)")
	assert.Equal(t, int64(3000), again[0].RateLimitedWaitMs)
}

func TestPause429_UpdatesChannelStatus(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	ds := repository.NewDeliveryStore(pool)
	require.NoError(t, ds.Pause429(ctx, domain.ChannelSMS, t0.Add(3*time.Second), 3000, t0))
	require.NoError(t, ds.Pause429(ctx, domain.ChannelSMS, t0.Add(5*time.Second), 2000, t0.Add(3*time.Second)))
	var paused, last time.Time
	var ms, count int64
	require.NoError(t, pool.QueryRow(ctx, `SELECT paused_until, last_429_at, last_retry_after_ms, rescheduled_count
		FROM channel_status WHERE channel = 'sms'`).Scan(&paused, &last, &ms, &count))
	assert.True(t, paused.Equal(t0.Add(5*time.Second)))
	assert.True(t, last.Equal(t0.Add(3*time.Second)))
	assert.Equal(t, int64(2000), ms)
	assert.Equal(t, int64(2), count)
}

func TestCompleteFinished_CompletesOnlyDrained(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c := sending(t, pool, 2)
	ds := repository.NewDeliveryStore(pool)

	done, err := ds.CompleteFinished(ctx, t0)
	require.NoError(t, err)
	assert.Empty(t, done)

	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 2)
	require.NoError(t, err)
	_, err = ds.MarkSent(ctx, rows[0].ID, rows[0].ClaimID, "m1", t0)
	require.NoError(t, err)
	done, err = ds.CompleteFinished(ctx, t0)
	require.NoError(t, err)
	assert.Empty(t, done, "one row is still in flight")

	_, err = ds.MarkFailed(ctx, rows[1].ID, rows[1].ClaimID, "http_400", "m", t0)
	require.NoError(t, err)
	at := t0.Add(time.Minute)
	done, err = ds.CompleteFinished(ctx, at)
	require.NoError(t, err)
	assert.Equal(t, []int64{c.ID}, done)

	got, err := store.Get(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusCompleted, got.Status)
	assert.Equal(t, c.Version+1, got.Version)
	var completedAt time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT completed_at FROM campaigns WHERE id = $1`, c.ID).Scan(&completedAt))
	assert.True(t, completedAt.Equal(at))

	done, err = ds.CompleteFinished(ctx, at)
	require.NoError(t, err)
	assert.Empty(t, done, "completes once")
}

// Review Focus 2.
func TestCompleteFinished_IgnoresStopped(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c := sending(t, pool, 2)
	owner := c.CreatedBy
	_, err := store.Stop(ctx, c.ID, owner, t0)
	require.NoError(t, err)
	done, err := repository.NewDeliveryStore(pool).CompleteFinished(ctx, t0.Add(time.Hour))
	require.NoError(t, err)
	assert.Empty(t, done)
	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, domain.StatusStopped, got.Status)
}

func TestCompleteFinished_EventHasNullActor(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c := sending(t, pool, 1)
	ds := repository.NewDeliveryStore(pool)
	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	_, err = ds.MarkSent(ctx, rows[0].ID, rows[0].ClaimID, "m1", t0)
	require.NoError(t, err)
	_, err = ds.CompleteFinished(ctx, t0)
	require.NoError(t, err)

	evs, err := store.Events(ctx, c.ID)
	require.NoError(t, err)
	last := evs[len(evs)-1]
	assert.Equal(t, domain.EventCompleted, last.Type)
	assert.Nil(t, last.ActorID)
	assert.Empty(t, last.ActorName)
	started := evs[len(evs)-2]
	assert.Equal(t, domain.EventStarted, started.Type)
	require.NotNil(t, started.ActorID)
}

func TestQueueStats(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	sending(t, pool, 3)
	ds := repository.NewDeliveryStore(pool)
	stats, err := ds.QueueStats(ctx, t0.Add(10*time.Second))
	require.NoError(t, err)
	assert.Equal(t, repository.QueueStat{Depth: 3, OldestAge: 10 * time.Second}, stats[domain.ChannelSMS])
	assert.Equal(t, repository.QueueStat{}, stats[domain.ChannelEmail])
}

func lockDB(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	return url, pool
}

func TestChannelLock_SecondFailsUntilReleased(t *testing.T) {
	ctx := context.Background()
	url, _ := lockDB(t)
	first, ok, err := repository.TryChannelLock(ctx, url, domain.ChannelSMS)
	require.NoError(t, err)
	require.True(t, ok)
	_, ok, err = repository.TryChannelLock(ctx, url, domain.ChannelSMS)
	require.NoError(t, err)
	assert.False(t, ok)
	email, ok, err := repository.TryChannelLock(ctx, url, domain.ChannelEmail)
	require.NoError(t, err)
	assert.True(t, ok, "each channel has its own lock")
	require.NoError(t, email.Release(ctx))

	require.NoError(t, first.Alive(ctx))
	require.NoError(t, first.Release(ctx))
	second, ok, err := repository.TryChannelLock(ctx, url, domain.ChannelSMS)
	require.NoError(t, err)
	assert.True(t, ok)
	require.NoError(t, second.Release(ctx))
}

// Review Focus 4.
func TestChannelLock_TerminatedBackendReleases(t *testing.T) {
	ctx := context.Background()
	url, pool := lockDB(t)
	held, ok, err := repository.TryChannelLock(ctx, url, domain.ChannelSMS)
	require.NoError(t, err)
	require.True(t, ok)

	var pids []int32
	rows, err := pool.Query(ctx, `SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND granted
		   AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`)
	require.NoError(t, err)
	for rows.Next() {
		var pid int32
		require.NoError(t, rows.Scan(&pid))
		pids = append(pids, pid)
	}
	require.NoError(t, rows.Err())
	require.Len(t, pids, 1)
	_, err = pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, pids[0])
	require.NoError(t, err)

	assert.Error(t, held.Alive(ctx), "the holder learns it lost the lock")
	require.Eventually(t, func() bool {
		l, ok, err := repository.TryChannelLock(ctx, url, domain.ChannelSMS)
		if err != nil || !ok {
			return false
		}
		_ = l.Release(ctx)
		return true
	}, 5*time.Second, 50*time.Millisecond)
	_ = held.Release(ctx)
}

// Final review, Important 2: a row in flight when the campaign is stopped
// must still settle. If its lease expires (worker died, write failed) it is
// claimed again with the same idempotency key; nothing else of a stopped
// campaign is claimed.
func TestClaim_StoppedCampaignExpiredInFlightReclaimed(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c := sending(t, pool, 3)
	ds := repository.NewDeliveryStore(pool)
	first, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	require.Len(t, first, 1)
	_, err = store.Stop(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)

	again, _, err := ds.Claim(ctx, domain.ChannelSMS, t0.Add(lease/2), lease, 10)
	require.NoError(t, err)
	assert.Empty(t, again, "the lease is still held")
	again, _, err = ds.Claim(ctx, domain.ChannelSMS, t0.Add(lease+time.Millisecond), lease, 10)
	require.NoError(t, err)
	require.Len(t, again, 1, "only the expired in-flight row; cancelled rows stay cancelled")
	assert.Equal(t, first[0].ID, again[0].ID)
	assert.Equal(t, map[string]int{domain.DeliveryInFlight: 1, domain.DeliveryCancelled: 2}, statusCounts(t, pool, c.ID))
}

// Final review, Important 2: a retryable result of a row that was in flight
// when the campaign was stopped cancels the row instead of queueing it
// forever (a stopped campaign is never claimed for pending rows).
func TestSettle_RetryAfterStopCancels(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c := sending(t, pool, 2)
	ds := repository.NewDeliveryStore(pool)
	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 2)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	_, err = store.Stop(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)

	ok, err := ds.MarkRetry(ctx, rows[0].ID, rows[0].ClaimID, t0.Add(time.Second), "http_503", "x", t0)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = ds.Reschedule429(ctx, rows[1].ID, rows[1].ClaimID, t0.Add(time.Second), 1000, t0)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, map[string]int{domain.DeliveryCancelled: 2}, statusCounts(t, pool, c.ID))
}

// Final review, Important 3: ClaimHeld claims only while the given backend
// holds the channel's advisory lock.
func TestClaimHeld_OnlyWhileLockHeld(t *testing.T) {
	ctx := context.Background()
	url, pool := lockDB(t)
	_, c := sending(t, pool, 3)
	ds := repository.NewDeliveryStore(pool)

	l, ok, err := repository.TryChannelLock(ctx, url, domain.ChannelSMS)
	require.NoError(t, err)
	require.True(t, ok)
	other, ok, err := repository.TryChannelLock(ctx, url, domain.ChannelEmail)
	require.NoError(t, err)
	require.True(t, ok)
	t.Cleanup(func() { _ = other.Release(ctx) })

	rows, _, err := ds.ClaimHeld(ctx, other.PID(), domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	assert.Empty(t, rows, "the email lock does not allow claiming sms")
	rows, _, err = ds.ClaimHeld(ctx, l.PID(), domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	assert.Len(t, rows, 1)

	pid := l.PID()
	_, err = pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, int32(pid))
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		var n int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE pid = $1`, int32(pid)).Scan(&n))
		return n == 0
	}, 5*time.Second, 10*time.Millisecond)
	rows, skipped, err := ds.ClaimHeld(ctx, pid, domain.ChannelSMS, t0, lease, 10)
	require.NoError(t, err)
	assert.Empty(t, rows, "a terminated lock backend claims nothing")
	assert.Zero(t, skipped)
	assert.Equal(t, map[string]int{domain.DeliveryInFlight: 1, domain.DeliveryPending: 2}, statusCounts(t, pool, c.ID))
}

func TestPausedUntil_ReadsChannelStatus(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	ds := repository.NewDeliveryStore(pool)
	got, err := ds.PausedUntil(ctx, domain.ChannelSMS)
	require.NoError(t, err)
	assert.True(t, got.IsZero(), "never paused")

	until := t0.Add(3 * time.Second)
	require.NoError(t, ds.Pause429(ctx, domain.ChannelSMS, until, 3000, t0))
	got, err = ds.PausedUntil(ctx, domain.ChannelSMS)
	require.NoError(t, err)
	assert.True(t, got.Equal(until))
	got, err = ds.PausedUntil(ctx, domain.ChannelEmail)
	require.NoError(t, err)
	assert.True(t, got.IsZero(), "per channel")
}

// scheduledCampaign is an sms campaign with n recipients that an approver scheduled for at.
func scheduledCampaign(t *testing.T, pool *pgxpool.Pool, n int, at time.Time) (repository.CampaignStore, domain.Campaign, int64) {
	t.Helper()
	store, c, owner, approver := approvedCampaign(t, pool, n)
	c, err := store.Schedule(context.Background(), c.ID, approver, at, t0)
	require.NoError(t, err)
	return store, c, owner
}

func TestStartDue_OnlyDue(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	at := t0.Add(10 * time.Second)
	store, c, _ := scheduledCampaign(t, pool, 2, at)
	ds := repository.NewDeliveryStore(pool)

	ids, err := ds.StartDue(ctx, at.Add(-time.Second))
	require.NoError(t, err)
	assert.Empty(t, ids)
	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, at.Add(-time.Second), lease, 10)
	require.NoError(t, err)
	assert.Empty(t, rows, "nothing is sent before the scheduled time")

	ids, err = ds.StartDue(ctx, at)
	require.NoError(t, err)
	assert.Equal(t, []int64{c.ID}, ids)
	got, err := store.Get(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusSending, got.Status)
	require.NotNil(t, got.StartedAt)
	assert.True(t, got.StartedAt.Equal(at))
	evs, _ := store.Events(ctx, c.ID)
	last := evs[len(evs)-1]
	assert.Equal(t, domain.EventStarted, last.Type)
	assert.Nil(t, last.ActorID, "the worker starts it (D57)")

	rows, _, err = ds.Claim(ctx, domain.ChannelSMS, at, lease, 10)
	require.NoError(t, err)
	assert.Len(t, rows, 2)
}

// Review Focus 2.
func TestStartDue_ConcurrentOneEvent(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	at := t0.Add(time.Second)
	store, c, _ := scheduledCampaign(t, pool, 1, at)
	ds := repository.NewDeliveryStore(pool)

	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids, err := ds.StartDue(ctx, at)
			assert.NoError(t, err)
			mu.Lock()
			total += len(ids)
			mu.Unlock()
		}()
	}
	wg.Wait()
	assert.Equal(t, 1, total)
	evs, _ := store.Events(ctx, c.ID)
	started := 0
	for _, e := range evs {
		if e.Type == domain.EventStarted {
			started++
		}
	}
	assert.Equal(t, 1, started)
}

// Review Focus 3.
func TestStartDue_IgnoresStopped(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	at := t0.Add(time.Second)
	store, c, owner := scheduledCampaign(t, pool, 2, at)
	_, err := store.Stop(ctx, c.ID, owner, t0)
	require.NoError(t, err)

	ids, err := repository.NewDeliveryStore(pool).StartDue(ctx, at.Add(time.Second))
	require.NoError(t, err)
	assert.Empty(t, ids)
	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, domain.StatusStopped, got.Status)
	assert.Equal(t, map[string]int{"cancelled": 2}, statusCounts(t, pool, c.ID))
}
