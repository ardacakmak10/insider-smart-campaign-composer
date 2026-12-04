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
