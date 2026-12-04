package delivery_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// dueStore records StartDue calls; the SQL itself is tested in the repository package.
type dueStore struct {
	repository.DeliveryStore
	calls chan time.Time
}

func (s *dueStore) StartDue(_ context.Context, now time.Time) ([]int64, error) {
	s.calls <- now
	return []int64{7}, nil
}

func TestRunScheduler_StartsDueCampaign(t *testing.T) {
	clk := clock.NewFake(t0)
	store := &dueStore{calls: make(chan time.Time, 10)}
	logs := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		delivery.RunScheduler(ctx, store, clk, 10*time.Millisecond, slog.New(slog.NewJSONHandler(logs, nil)))
		close(done)
	}()
	select {
	case at := <-store.calls:
		assert.True(t, at.Equal(t0), "uses the injected clock")
	case <-time.After(2 * time.Second):
		t.Fatal("StartDue was not called")
	}
	cancel()
	<-done
	assert.Contains(t, logs.String(), `"campaign_id":7`)
}
