package mockprovider_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/mockprovider"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadConfig_Defaults(t *testing.T) {
	cfg, err := mockprovider.LoadConfig(env(nil))
	require.NoError(t, err)
	assert.Equal(t, mockprovider.Config{
		Addr: ":9090", Seed: 1, FailRate: 0.02, RateLimitRate: 0.002, RetryAfter: 2 * time.Second,
		LatencyMin: 20 * time.Millisecond, LatencyMax: 120 * time.Millisecond,
		LostRate: 0.002, LostDelay: 7 * time.Second,
	}, cfg)
}

func TestLoadConfig_RatesValidated(t *testing.T) {
	for _, bad := range []map[string]string{
		{"MOCK_FAIL_RATE": "-0.1"},
		{"MOCK_RATE_LIMIT_RATE": "1.5"},
		{"MOCK_LOST_RATE": "abc"},
		{"MOCK_FAIL_RATE": "0.6", "MOCK_RATE_LIMIT_RATE": "0.5"},
		{"MOCK_LATENCY_MIN": "200ms", "MOCK_LATENCY_MAX": "100ms"},
		{"MOCK_SEED": "x"},
		{"MOCK_RETRY_AFTER": "soon"},
	} {
		_, err := mockprovider.LoadConfig(env(bad))
		assert.Error(t, err, bad)
	}
	cfg, err := mockprovider.LoadConfig(env(map[string]string{"MOCK_FAIL_RATE": "0", "MOCK_LATENCY_MIN": "0s", "MOCK_LATENCY_MAX": "0s"}))
	require.NoError(t, err)
	assert.Zero(t, cfg.FailRate)
	assert.Zero(t, cfg.LatencyMax)
}
