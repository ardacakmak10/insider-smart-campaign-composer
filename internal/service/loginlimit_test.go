package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func TestLoginLimiter_BlocksAfterLimitPerIP(t *testing.T) {
	clk := clock.NewFake(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	l := service.NewLoginLimiter(3, clk)

	for i := 0; i < 3; i++ {
		ok, _ := l.Allow("10.0.0.1")
		assert.True(t, ok, "deneme %d", i+1)
	}
	ok, retry := l.Allow("10.0.0.1")
	assert.False(t, ok, "4. deneme reddedilmeli")
	assert.Equal(t, time.Minute, retry, "pencere yeni basladi; tam bir dakika beklenir")

	ok, _ = l.Allow("10.0.0.2")
	assert.True(t, ok, "baska IP etkilenmemeli")

	clk.Advance(40 * time.Second)
	ok, retry = l.Allow("10.0.0.1")
	assert.False(t, ok)
	assert.Equal(t, 20*time.Second, retry)

	clk.Advance(21 * time.Second)
	ok, _ = l.Allow("10.0.0.1")
	assert.True(t, ok, "pencere bitince tekrar izin verilmeli")
}
