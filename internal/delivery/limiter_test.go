package delivery_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
)

var t0 = time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

func TestLimiter_StartsFull(t *testing.T) {
	l := delivery.NewLimiter(100, 10, t0)
	assert.Equal(t, 10, l.Available(t0))
	assert.Zero(t, l.Next(t0))
	l.Take(t0, 10)
	assert.Zero(t, l.Available(t0))
	assert.Equal(t, 10*time.Millisecond, l.Next(t0))
}

// D11: with a fake clock, no 1 s window ever holds more than rate + burst,
// and the limiter does not slow down below the rate either.
func TestLimiter_NeverExceedsRate(t *testing.T) {
	const rate, burst = 100, 10
	l := delivery.NewLimiter(rate, burst, t0)
	var taken []time.Time
	for now := t0; now.Before(t0.Add(10 * time.Second)); now = now.Add(time.Millisecond) {
		n := l.Available(now)
		l.Take(now, n)
		for range n {
			taken = append(taken, now)
		}
	}
	assert.LessOrEqual(t, len(taken), 10*rate+burst)
	assert.GreaterOrEqual(t, len(taken), 10*rate-1)
	for i := range taken {
		j := i
		for j < len(taken) && taken[j].Sub(taken[i]) < time.Second {
			j++
		}
		if !assert.LessOrEqual(t, j-i, rate+burst, "window starting %s", taken[i].Sub(t0)) {
			return
		}
	}
}
