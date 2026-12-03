package clock_test

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

func TestFake_AdvanceAndSet(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	f := clock.NewFake(t0)
	assert.Equal(t, t0, f.Now())

	f.Advance(30 * time.Second)
	assert.Equal(t, t0.Add(30*time.Second), f.Now())

	t1 := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	f.Set(t1)
	assert.Equal(t, t1, f.Now())
}

func TestFake_IsSafeForConcurrentUse(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	f := clock.NewFake(t0)

	var wg sync.WaitGroup
	for range 100 {
		wg.Add(2)
		go func() { defer wg.Done(); f.Advance(time.Second) }()
		go func() { defer wg.Done(); _ = f.Now() }()
	}
	wg.Wait()

	assert.Equal(t, t0.Add(100*time.Second), f.Now())
}

func TestSystem_ReturnsUTC(t *testing.T) {
	var c clock.Clock = clock.System{}
	assert.Equal(t, time.UTC, c.Now().Location())
}
