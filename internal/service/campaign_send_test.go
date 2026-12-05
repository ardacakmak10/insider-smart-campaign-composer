package service_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func (e *env) approved(t *testing.T, who string) domain.Campaign {
	t.Helper()
	c := e.submitted(t, who)
	approver := "mehmet"
	if who == "mehmet" {
		approver = "zeynep"
	}
	c, err := e.svc.Approve(context.Background(), e.users[approver], c.ID, c.Version)
	require.NoError(t, err)
	return c
}

// Review Focus 5.
func TestStart_ConcurrentOneWins(t *testing.T) {
	e := newEnv(t, nil)
	c := e.approved(t, "ayse")
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, who := range []string{"mehmet", "zeynep"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Start(context.Background(), e.users[who], c.ID)
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			assert.ErrorIs(t, err, service.ErrInvalidState)
		}
	}
	assert.Equal(t, 1, ok)
	started := 0
	for _, typ := range eventTypes(t, e, c.ID) {
		if typ == domain.EventStarted {
			started++
		}
	}
	assert.Equal(t, 1, started)
}

func TestStart_AfterStopIsInvalidState(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	c := e.approved(t, "ayse")
	_, err := e.svc.Start(ctx, e.users["mehmet"], c.ID)
	require.NoError(t, err)
	got, err := e.svc.Stop(ctx, e.users["ayse"], c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusStopped, got.Status)
	_, err = e.svc.Start(ctx, e.users["mehmet"], c.ID)
	assert.ErrorIs(t, err, service.ErrInvalidState, "a stopped send never restarts (D22)")
	_, err = e.svc.Stop(ctx, e.users["mehmet"], c.ID)
	assert.ErrorIs(t, err, service.ErrInvalidState)
}

func TestStart_NotApprovedIsInvalidState(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	c := e.submitted(t, "ayse")
	_, err := e.svc.Start(ctx, e.users["mehmet"], c.ID)
	assert.ErrorIs(t, err, service.ErrInvalidState)
	_, err = e.svc.Stop(ctx, e.users["mehmet"], c.ID)
	assert.ErrorIs(t, err, service.ErrInvalidState)
	_, err = e.svc.Start(ctx, e.users["mehmet"], 999)
	assert.ErrorIs(t, err, service.ErrNotFound)
}

func TestStart_Permissions(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	own := e.approved(t, "zeynep")
	_, err := e.svc.Start(ctx, e.users["can"], own.ID)
	assert.ErrorIs(t, err, service.ErrForbidden)

	_, err = e.svc.Start(ctx, e.users["zeynep"], own.ID)
	require.NoError(t, err, "the owner with the approver role starts their own campaign (D64)")
	_, err = e.svc.Stop(ctx, e.users["can"], own.ID)
	assert.ErrorIs(t, err, service.ErrForbidden, "an editor who is not the owner cannot stop")
	_, err = e.svc.Stop(ctx, e.users["zeynep"], own.ID)
	assert.NoError(t, err, "the owner can stop")
}

// Review Focus 1.
func TestSchedule_Bounds(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	for _, at := range []time.Time{campNow, campNow.Add(-time.Second), campNow.Add(30*24*time.Hour + time.Second)} {
		c := e.approved(t, "ayse")
		_, err := e.svc.Schedule(ctx, e.users["mehmet"], c.ID, at)
		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, at.String())
		assert.Contains(t, verr.Fields, "scheduled_at")
	}

	c := e.approved(t, "ayse")
	got, err := e.svc.Schedule(ctx, e.users["mehmet"], c.ID, campNow.Add(30*24*time.Hour))
	require.NoError(t, err, "exactly 30 days is allowed")
	assert.Equal(t, domain.StatusScheduled, got.Status)

	c = e.approved(t, "ayse")
	at, err := time.Parse(time.RFC3339, "2026-12-05T13:00:00+03:00")
	require.NoError(t, err)
	got, err = e.svc.Schedule(ctx, e.users["mehmet"], c.ID, at)
	require.NoError(t, err)
	require.NotNil(t, got.ScheduledAt)
	assert.True(t, got.ScheduledAt.Equal(time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)))
}

func TestSchedule_Permissions(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	at := campNow.Add(time.Hour)
	c := e.approved(t, "ayse")
	_, err := e.svc.Schedule(ctx, e.users["can"], c.ID, at)
	assert.ErrorIs(t, err, service.ErrForbidden, "editor")
	own := e.approved(t, "zeynep")
	_, err = e.svc.Schedule(ctx, e.users["zeynep"], own.ID, at)
	require.NoError(t, err, "the owner with the approver role schedules their own campaign (D64)")
	// Yetki ve kayit kontrolu saatten once gelir: gecmis saat 403/404'u gizlemez.
	_, err = e.svc.Schedule(ctx, e.users["can"], c.ID, campNow.Add(-time.Hour))
	assert.ErrorIs(t, err, service.ErrForbidden, "editor with a past time")
	_, err = e.svc.Schedule(ctx, e.users["mehmet"], 999999, campNow.Add(-time.Hour))
	assert.ErrorIs(t, err, service.ErrNotFound, "missing campaign with a past time")
}

func TestStop_Scheduled(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	c := e.approved(t, "ayse")
	_, err := e.svc.Schedule(ctx, e.users["mehmet"], c.ID, campNow.Add(time.Hour))
	require.NoError(t, err)
	got, err := e.svc.Stop(ctx, e.users["ayse"], c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusStopped, got.Status)
}

// D65: pause and resume follow the stop rule (owner or approver).
func TestPauseResume_Permissions(t *testing.T) {
	e := newEnv(t, nil)
	ctx := context.Background()
	draft := e.approved(t, "ayse")
	_, err := e.svc.Pause(ctx, e.users["ayse"], draft.ID)
	assert.ErrorIs(t, err, service.ErrInvalidState, "approved is not sending")

	c, err := e.svc.Start(ctx, e.users["mehmet"], draft.ID)
	require.NoError(t, err)
	_, err = e.svc.Resume(ctx, e.users["ayse"], c.ID)
	assert.ErrorIs(t, err, service.ErrInvalidState, "sending is not paused")
	_, err = e.svc.Pause(ctx, e.users["can"], c.ID)
	assert.ErrorIs(t, err, service.ErrForbidden, "editor, not owner")

	got, err := e.svc.Pause(ctx, e.users["ayse"], c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusPaused, got.Status)
	_, err = e.svc.Resume(ctx, e.users["can"], c.ID)
	assert.ErrorIs(t, err, service.ErrForbidden)
	got, err = e.svc.Resume(ctx, e.users["mehmet"], c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusSending, got.Status)

	_, err = e.svc.Pause(ctx, e.users["mehmet"], c.ID)
	require.NoError(t, err)
	got, err = e.svc.Stop(ctx, e.users["ayse"], c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.StatusStopped, got.Status, "cancel from paused")
}
