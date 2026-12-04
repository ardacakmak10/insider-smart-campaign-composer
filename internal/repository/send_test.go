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

// approvedCampaign is an sms campaign of ayse with n customers, approved by mehmet.
func approvedCampaign(t *testing.T, pool *pgxpool.Pool, n int) (repository.CampaignStore, domain.Campaign, int64, int64) {
	t.Helper()
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	for range n {
		addCustomer(t, pool, "Ali", "Ankara", true, true)
	}
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)
	c, err := store.Approve(context.Background(), approveInput(t, c, approver, t0))
	require.NoError(t, err)
	return store, c, owner, approver
}

func TestStart_ApprovedBecomesSending(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c, owner, approver := approvedCampaign(t, pool, 2)

	_, err := store.Start(ctx, c.ID, owner, t0)
	assert.ErrorIs(t, err, repository.ErrConflict, "the owner never starts (D2)")

	at := t0.Add(time.Hour)
	got, err := store.Start(ctx, c.ID, approver, at)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusSending, got.Status)
	assert.Equal(t, c.Version+1, got.Version)
	var started time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT started_at FROM campaigns WHERE id = $1`, c.ID).Scan(&started))
	assert.True(t, started.Equal(at))
	evs, _ := store.Events(ctx, c.ID)
	assert.Equal(t, domain.EventStarted, evs[len(evs)-1].Type)

	_, err = store.Start(ctx, c.ID, approver, at)
	assert.ErrorIs(t, err, repository.ErrConflict, "only from approved")
}

func TestStop_CancelsPendingKeepsInFlight(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c, owner, approver := approvedCampaign(t, pool, 3)

	_, err := store.Stop(ctx, c.ID, owner, t0)
	assert.ErrorIs(t, err, repository.ErrConflict, "only from sending")

	_, err = store.Start(ctx, c.ID, approver, t0)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE deliveries SET status = 'in_flight' WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY customer_id LIMIT 1)`, c.ID)
	require.NoError(t, err)

	at := t0.Add(time.Hour)
	got, err := store.Stop(ctx, c.ID, owner, at)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusStopped, got.Status)
	var stoppedBy int64
	var stoppedAt time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT stopped_by, stopped_at FROM campaigns WHERE id = $1`, c.ID).Scan(&stoppedBy, &stoppedAt))
	assert.Equal(t, owner, stoppedBy)
	assert.True(t, stoppedAt.Equal(at))

	statuses := map[string]int{}
	for _, d := range deliveries(t, pool, c.ID) {
		statuses[d.Status]++
	}
	assert.Equal(t, map[string]int{"in_flight": 1, "cancelled": 2}, statuses)
	evs, _ := store.Events(ctx, c.ID)
	assert.Equal(t, domain.EventStopped, evs[len(evs)-1].Type)
	assert.JSONEq(t, `{"cancelled":2}`, string(evs[len(evs)-1].Payload))
}

func TestList_ProgressForSendingCampaigns(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c := sending(t, pool, 3)
	_, draft := newCampaign(t, pool, c.CreatedBy, "email")
	_, err := pool.Exec(ctx, `UPDATE deliveries SET status = 'sent' WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY id LIMIT 1)`, c.ID)
	require.NoError(t, err)

	all, err := store.List(ctx, "")
	require.NoError(t, err)
	byID := map[int64]domain.Campaign{}
	for _, x := range all {
		byID[x.ID] = x
	}
	assert.Equal(t, &domain.Progress{Total: 3, Done: 1}, byID[c.ID].Progress)
	assert.Nil(t, byID[draft.ID].Progress)

	got, err := store.Get(ctx, c.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Progress, "only the list carries progress")
}

func TestGet_SendTimestamps(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c, owner, approver := approvedCampaign(t, pool, 1)
	started := t0.Add(time.Minute)
	_, err := store.Start(ctx, c.ID, approver, started)
	require.NoError(t, err)
	stopped := t0.Add(2 * time.Minute)
	_, err = store.Stop(ctx, c.ID, owner, stopped)
	require.NoError(t, err)

	got, err := store.Get(ctx, c.ID)
	require.NoError(t, err)
	require.NotNil(t, got.StartedAt)
	require.NotNil(t, got.StoppedAt)
	assert.True(t, got.StartedAt.Equal(started))
	assert.True(t, got.StoppedAt.Equal(stopped))
	assert.Nil(t, got.CompletedAt)
}

func TestSchedule_ApprovedBecomesScheduled(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c, owner, approver := approvedCampaign(t, pool, 2)
	when := t0.Add(time.Hour)

	_, err := store.Schedule(ctx, c.ID, owner, when, t0)
	assert.ErrorIs(t, err, repository.ErrConflict, "the owner never schedules (D2)")

	got, err := store.Schedule(ctx, c.ID, approver, when, t0)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusScheduled, got.Status)
	require.NotNil(t, got.ScheduledAt)
	assert.True(t, got.ScheduledAt.Equal(when))
	assert.Equal(t, c.Version+1, got.Version)
	evs, _ := store.Events(ctx, c.ID)
	assert.Equal(t, domain.EventScheduled, evs[len(evs)-1].Type)

	_, err = store.Schedule(ctx, c.ID, approver, when, t0)
	assert.ErrorIs(t, err, repository.ErrConflict, "only from approved")
}

func TestStop_ScheduledCancelsAll(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	store, c, owner, approver := approvedCampaign(t, pool, 3)
	_, err := store.Schedule(ctx, c.ID, approver, t0.Add(time.Hour), t0)
	require.NoError(t, err)

	at := t0.Add(time.Minute)
	got, err := store.Stop(ctx, c.ID, owner, at)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusStopped, got.Status)
	require.NotNil(t, got.StoppedAt)
	assert.True(t, got.StoppedAt.Equal(at))
	assert.Equal(t, map[string]int{"cancelled": 3}, statusCounts(t, pool, c.ID))
}
