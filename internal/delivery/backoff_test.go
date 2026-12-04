package delivery_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
)

func TestBackoff_FullJitterBounds(t *testing.T) {
	base, maxD := time.Second, time.Minute
	zero := func() float64 { return 0 }
	top := func() float64 { return 0.999 }
	assert.Zero(t, delivery.Backoff(1, base, maxD, zero))
	assert.Equal(t, 999*time.Millisecond, delivery.Backoff(1, base, maxD, top))
	assert.Equal(t, 1998*time.Millisecond, delivery.Backoff(2, base, maxD, top))
	assert.Equal(t, 3996*time.Millisecond, delivery.Backoff(3, base, maxD, top))
	assert.Equal(t, 59940*time.Millisecond, delivery.Backoff(10, base, maxD, top), "capped at max")
	for _, attempt := range []int{0, 63, 64, 1000} {
		d := delivery.Backoff(attempt, base, maxD, top)
		assert.GreaterOrEqual(t, d, time.Duration(0), attempt)
		assert.LessOrEqual(t, d, maxD, "no overflow at attempt %d", attempt)
	}
}
