package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// Pause leaves every delivery row as it is; resume continues with the same rows (D65).
func TestPause_KeepsRowsAndResumeContinues(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	store, c := sending(t, gdb, 3)
	owner := c.CreatedBy
	err := gdb.WithContext(ctx).Exec(`UPDATE deliveries SET status = 'in_flight' WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY customer_id LIMIT 1)`, c.ID).Error
	require.NoError(t, err)

	got, err := store.Pause(ctx, c.ID, owner, t0)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPaused, got.Status)
	assert.Equal(t, map[string]int{domain.DeliveryPending: 2, domain.DeliveryInFlight: 1}, statusCounts(t, gdb, c.ID))
	evs, _ := store.Events(ctx, c.ID)
	last := evs[len(evs)-1]
	assert.Equal(t, domain.EventPaused, last.Type)
	require.NotNil(t, last.ActorID)
	assert.Equal(t, owner, *last.ActorID)

	_, err = store.Pause(ctx, c.ID, owner, t0)
	assert.ErrorIs(t, err, repository.ErrConflict, "only from sending")

	got, err = store.Resume(ctx, c.ID, owner, t0.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, domain.StatusSending, got.Status)
	evs, _ = store.Events(ctx, c.ID)
	assert.Equal(t, domain.EventResumed, evs[len(evs)-1].Type)
	assert.Equal(t, map[string]int{domain.DeliveryPending: 2, domain.DeliveryInFlight: 1}, statusCounts(t, gdb, c.ID))

	_, err = store.Resume(ctx, c.ID, owner, t0)
	assert.ErrorIs(t, err, repository.ErrConflict, "only from paused")
}

func TestStop_FromPausedCancelsPending(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	store, c := sending(t, gdb, 2)
	_, err := store.Pause(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)
	got, err := store.Stop(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusStopped, got.Status)
	assert.Equal(t, map[string]int{domain.DeliveryCancelled: 2}, statusCounts(t, gdb, c.ID))
}

// Review Focus 2: a row lost in flight during the pause is claimed again; pending rows wait.
func TestClaim_PausedCampaignOnlyExpiredInFlight(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	store, c := sending(t, gdb, 3)
	ds := repository.NewDeliveryStore(gdb)
	first, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	require.Len(t, first, 1)
	_, err = store.Pause(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)

	again, _, err := ds.Claim(ctx, domain.ChannelSMS, t0.Add(lease/2), lease, 10)
	require.NoError(t, err)
	assert.Empty(t, again, "pending rows of a paused campaign are not claimed")
	again, _, err = ds.Claim(ctx, domain.ChannelSMS, t0.Add(lease+time.Millisecond), lease, 10)
	require.NoError(t, err)
	require.Len(t, again, 1, "only the expired in-flight row")
	assert.Equal(t, first[0].ID, again[0].ID)
	assert.Equal(t, map[string]int{domain.DeliveryInFlight: 1, domain.DeliveryPending: 2}, statusCounts(t, gdb, c.ID))
}

// Review Focus 1: a retry during the pause goes back to pending, not cancelled.
func TestSettle_RetryWhilePausedStaysPending(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	store, c := sending(t, gdb, 2)
	ds := repository.NewDeliveryStore(gdb)
	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 2)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	_, err = store.Pause(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)

	ok, err := ds.MarkRetry(ctx, rows[0].ID, rows[0].ClaimID, t0.Add(time.Second), "http_503", "x", t0)
	require.NoError(t, err)
	assert.True(t, ok)
	ok, err = ds.Reschedule429(ctx, rows[1].ID, rows[1].ClaimID, t0.Add(time.Second), 1000, t0)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, map[string]int{domain.DeliveryPending: 2}, statusCounts(t, gdb, c.ID))
}

// Review Focus 3: a paused campaign never completes, even with nothing left to send.
func TestCompleteFinished_PausedWithNothingLeftCompletes(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	store, c := sending(t, gdb, 2)
	err := gdb.WithContext(ctx).Exec(`UPDATE deliveries SET status = 'sent' WHERE campaign_id = $1`, c.ID).Error
	require.NoError(t, err)
	_, err = store.Pause(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)
	done, err := repository.NewDeliveryStore(gdb).CompleteFinished(ctx, t0.Add(time.Hour))
	require.NoError(t, err)
	assert.Equal(t, []int64{c.ID}, done)
	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, domain.StatusCompleted, got.Status)
}

func TestCompleteFinished_PausedWithRowsLeftStaysPaused(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	store, c := sending(t, gdb, 3)
	ds := repository.NewDeliveryStore(gdb)
	var ids []string
	rows, err := gdb.WithContext(ctx).Raw(`SELECT id::text FROM deliveries WHERE campaign_id = $1 ORDER BY id`, c.ID).Rows()
	require.NoError(t, err)
	for rows.Next() {
		var id string
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	require.Len(t, ids, 3)
	set := func(id, status string) {
		err := gdb.WithContext(ctx).Exec(`UPDATE deliveries SET status = $2, locked_until = CASE WHEN $2 = 'in_flight' THEN $3::timestamptz END WHERE id = $1::uuid`,
			id, status, t0.Add(time.Hour)).Error
		require.NoError(t, err)
	}
	set(ids[0], "sent")
	set(ids[1], "in_flight")
	_, err = store.Pause(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)

	done, err := ds.CompleteFinished(ctx, t0.Add(time.Minute))
	require.NoError(t, err)
	assert.Empty(t, done, "pending and in_flight left")

	set(ids[2], "sent")
	done, err = ds.CompleteFinished(ctx, t0.Add(time.Minute))
	require.NoError(t, err)
	assert.Empty(t, done, "in_flight left")
	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, domain.StatusPaused, got.Status)

	set(ids[1], "sent")
	done, err = ds.CompleteFinished(ctx, t0.Add(time.Minute))
	require.NoError(t, err)
	assert.Equal(t, []int64{c.ID}, done)
}

// Final review, Important 1: the list keeps showing progress while paused.
func TestList_ProgressForPausedCampaigns(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	store, c := sending(t, gdb, 3)
	err := gdb.WithContext(ctx).Exec(`UPDATE deliveries SET status = 'sent' WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY id LIMIT 1)`, c.ID).Error
	require.NoError(t, err)
	_, err = store.Pause(ctx, c.ID, c.CreatedBy, t0)
	require.NoError(t, err)

	all, err := store.List(ctx, "")
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, &domain.Progress{Total: 3, Done: 1}, all[0].Progress)
}
