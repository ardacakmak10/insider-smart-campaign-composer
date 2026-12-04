package config_test

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
)

// env, testlerde os.Getenv yerine gecen sahte bir okuyucu doner.
func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoad_EmptyEnvUsesDefaultsAndMockMode(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)

	assert.Equal(t, ":8080", c.HTTPAddr)
	assert.Equal(t, slog.LevelInfo, c.LogLevel)
	assert.Equal(t, config.LLMModeMock, c.LLM.Mode)
	assert.Equal(t, "claude-opus-5-5", c.LLM.Model)
	assert.Equal(t, 8*time.Hour, c.Session.TTL)
	assert.False(t, c.Session.CookieSecure)
	assert.Equal(t, 100, c.Delivery.RatePerSec)
	assert.Equal(t, 10, c.Delivery.Burst)
	assert.Equal(t, 5*time.Second, c.Delivery.ProviderTimeout)
	assert.Equal(t, 30*time.Second, c.Delivery.LeaseDuration)
	assert.Equal(t, 5, c.Delivery.MaxAttempts)
	assert.Equal(t, time.Second, c.Delivery.BackoffBase)
	assert.Equal(t, 60*time.Second, c.Delivery.BackoffMax)
	assert.Equal(t, 60*time.Second, c.Delivery.RetryAfterCap)
	assert.Equal(t, 10*time.Minute, c.Delivery.MaxRateLimitedWait)
	assert.Equal(t, 32, c.Delivery.Concurrency)
}

func TestLoad_KeyMeansAnthropicMode(t *testing.T) {
	c, err := config.Load(env(map[string]string{"ANTHROPIC_API_KEY": "sk-test"}))
	require.NoError(t, err)

	assert.Equal(t, config.LLMModeAnthropic, c.LLM.Mode)
	assert.Equal(t, "sk-test", c.LLM.APIKey)
}

func TestLoad_WhitespaceKeyMeansMock(t *testing.T) {
	c, err := config.Load(env(map[string]string{"ANTHROPIC_API_KEY": "   "}))
	require.NoError(t, err)

	assert.Equal(t, config.LLMModeMock, c.LLM.Mode)
	assert.Empty(t, c.LLM.APIKey)
}

func TestLoad_RejectsLeaseNotLongerThanTimeout(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"LEASE_DURATION":   "5s",
		"PROVIDER_TIMEOUT": "5s",
	}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "LEASE_DURATION")
}

func TestLoad_RejectsMalformedDuration(t *testing.T) {
	_, err := config.Load(env(map[string]string{"SESSION_TTL": "abc"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SESSION_TTL")
}

func TestLoad_RejectsUnknownLogLevel(t *testing.T) {
	_, err := config.Load(env(map[string]string{"LOG_LEVEL": "xyz"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "LOG_LEVEL")
}

func TestLoad_RejectsMalformedBoolean(t *testing.T) {
	_, err := config.Load(env(map[string]string{"COOKIE_SECURE": "belki"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "COOKIE_SECURE")
}

func TestConfig_LogValueRedactsAPIKey(t *testing.T) {
	c, err := config.Load(env(map[string]string{"ANTHROPIC_API_KEY": "sk-secret-123"}))
	require.NoError(t, err)

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("config", "config", c)

	assert.NotContains(t, buf.String(), "sk-secret-123")
	assert.Contains(t, buf.String(), "[redacted]")
}

func TestConfig_LogValueWritesReadableDurations(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("config", "config", c)

	assert.Contains(t, buf.String(), `"session_ttl":"8h0m0s"`)
	assert.Contains(t, buf.String(), `"lease_duration":"30s"`)
}

func TestLoad_LoginAttemptsPerMinDefaultsTo10(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)
	assert.Equal(t, 10, c.Auth.LoginAttemptsPerMin)

	c, err = config.Load(env(map[string]string{"LOGIN_ATTEMPTS_PER_MIN": "3"}))
	require.NoError(t, err)
	assert.Equal(t, 3, c.Auth.LoginAttemptsPerMin)

	_, err = config.Load(env(map[string]string{"LOGIN_ATTEMPTS_PER_MIN": "0"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "LOGIN_ATTEMPTS_PER_MIN")
}

func TestLoad_SeedDemoPasswordDefaultsAndIsNotLogged(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)
	assert.Equal(t, "demo1234", c.Seed.DemoPassword)

	c, err = config.Load(env(map[string]string{"SEED_DEMO_PASSWORD": "gizli-demo-sifre"}))
	require.NoError(t, err)
	assert.Equal(t, "gizli-demo-sifre", c.Seed.DemoPassword)

	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("x", "config", c)
	assert.NotContains(t, buf.String(), "gizli-demo-sifre")
}

func TestLoad_TimezoneDefaultsToIstanbul(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)
	assert.Equal(t, "Europe/Istanbul", c.Location.String())

	c, err = config.Load(env(map[string]string{"TIMEZONE": "UTC"}))
	require.NoError(t, err)
	assert.Equal(t, time.UTC.String(), c.Location.String())

	_, err = config.Load(env(map[string]string{"TIMEZONE": "Mars/Olympus"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "TIMEZONE")
}

func TestLoad_LLMDefaults(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)
	assert.Equal(t, "low", c.LLM.SegmentEffort)
	assert.Equal(t, "medium", c.LLM.ContentEffort)
	assert.Equal(t, 2, c.LLM.MaxRetries)
	assert.Equal(t, 120*time.Second, c.LLM.Timeout)
	assert.False(t, c.LLM.ServerFallback)
}

func TestLoad_LLMSettings(t *testing.T) {
	c, err := config.Load(env(map[string]string{
		"LLM_SEGMENT_EFFORT": "high", "LLM_CONTENT_EFFORT": "max", "LLM_MAX_RETRIES": "0",
		"LLM_TIMEOUT": "30s", "ANTHROPIC_SERVER_FALLBACK": "true",
	}))
	require.NoError(t, err)
	assert.Equal(t, "high", c.LLM.SegmentEffort)
	assert.Equal(t, "max", c.LLM.ContentEffort)
	assert.Equal(t, 0, c.LLM.MaxRetries, "0 turns SDK retries off")
	assert.Equal(t, 30*time.Second, c.LLM.Timeout)
	assert.True(t, c.LLM.ServerFallback)
}

func TestLoad_RejectsBadLLMSettings(t *testing.T) {
	cases := map[string]string{
		"LLM_SEGMENT_EFFORT": "extreme",
		"LLM_CONTENT_EFFORT": "LOW!",
		"LLM_MAX_RETRIES":    "6",
	}
	for name, v := range cases {
		_, err := config.Load(env(map[string]string{name: v}))
		require.Error(t, err, name)
		assert.Contains(t, err.Error(), name)
	}
	_, err := config.Load(env(map[string]string{"LLM_MAX_RETRIES": "-1"}))
	assert.ErrorContains(t, err, "LLM_MAX_RETRIES")
}

func TestConfig_LogValueShowsLLMSettingsNotKey(t *testing.T) {
	c, err := config.Load(env(map[string]string{"ANTHROPIC_API_KEY": "sk-secret-123"}))
	require.NoError(t, err)
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("cfg", "config", c)
	assert.Contains(t, buf.String(), `"llm_segment_effort":"low"`)
	assert.Contains(t, buf.String(), `"llm_content_effort":"medium"`)
	assert.Contains(t, buf.String(), `"llm_server_fallback":false`)
	assert.NotContains(t, buf.String(), "sk-secret-123")
}

func TestConfig_ProviderURL(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)
	assert.Equal(t, "http://mock-provider:9090", c.Delivery.ProviderURL)

	c, err = config.Load(env(map[string]string{"PROVIDER_URL": "http://localhost:9999"}))
	require.NoError(t, err)
	assert.Equal(t, "http://localhost:9999", c.Delivery.ProviderURL)

	for _, bad := range []string{"mock-provider:9090", "ftp://x", "http://", "::"} {
		_, err := config.Load(env(map[string]string{"PROVIDER_URL": bad}))
		assert.Error(t, err, bad)
	}
}

func TestLoad_SchedulePoll(t *testing.T) {
	c, err := config.Load(env(nil))
	require.NoError(t, err)
	assert.Equal(t, 5*time.Second, c.Delivery.SchedulePoll)
	_, err = config.Load(env(map[string]string{"SCHEDULE_POLL": "0"}))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SCHEDULE_POLL")
}
