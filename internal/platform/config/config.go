// Package config, uygulama ayarlarını ortam değişkenlerinden okur ve doğrular.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

// LLMMode, LLM çağrılarının gerçek API'ye mi mock'a mı gittiğini belirtir.
type LLMMode string

const (
	LLMModeMock      LLMMode = "mock"
	LLMModeAnthropic LLMMode = "anthropic"
)

type Config struct {
	HTTPAddr    string
	DatabaseURL string
	LogLevel    slog.Level
	LLM         LLMConfig
	Session     SessionConfig
	Delivery    DeliveryConfig
}

type LLMConfig struct {
	APIKey string
	Model  string
	Mode   LLMMode
}

type SessionConfig struct {
	TTL          time.Duration
	CookieSecure bool
}

// DeliveryConfig, gönderim worker'ının ayarlarıdır (tasarım dokümanı §10).
type DeliveryConfig struct {
	RatePerSec         int
	Burst              int
	ProviderTimeout    time.Duration
	LeaseDuration      time.Duration
	MaxAttempts        int
	BackoffBase        time.Duration
	BackoffMax         time.Duration
	RetryAfterCap      time.Duration
	MaxRateLimitedWait time.Duration
	Concurrency        int
}

// Load, ayarları getenv'den okur. Eksik değerler için varsayılanlar kullanılır;
// hatalı değerlerin hepsi tek bir hatada toplanır.
func Load(getenv func(string) string) (Config, error) {
	r := reader{getenv: getenv}

	key := strings.TrimSpace(getenv("ANTHROPIC_API_KEY"))
	mode := LLMModeMock
	if key != "" {
		mode = LLMModeAnthropic
	}

	c := Config{
		HTTPAddr:    r.str("HTTP_ADDR", ":8080"),
		DatabaseURL: r.str("DATABASE_URL", ""),
		LogLevel:    r.level("LOG_LEVEL", slog.LevelInfo),
		LLM: LLMConfig{
			APIKey: key,
			Model:  r.str("ANTHROPIC_MODEL", "claude-opus-5-5"),
			Mode:   mode,
		},
		Session: SessionConfig{
			TTL:          r.duration("SESSION_TTL", 8*time.Hour),
			CookieSecure: r.boolean("COOKIE_SECURE", false),
		},
		Delivery: DeliveryConfig{
			RatePerSec:         r.integer("RATE_LIMIT_PER_SEC", 100),
			Burst:              r.integer("RATE_BURST", 10),
			ProviderTimeout:    r.duration("PROVIDER_TIMEOUT", 5*time.Second),
			LeaseDuration:      r.duration("LEASE_DURATION", 30*time.Second),
			MaxAttempts:        r.integer("MAX_ATTEMPTS", 5),
			BackoffBase:        r.duration("BACKOFF_BASE", time.Second),
			BackoffMax:         r.duration("BACKOFF_MAX", 60*time.Second),
			RetryAfterCap:      r.duration("RETRY_AFTER_CAP", 60*time.Second),
			MaxRateLimitedWait: r.duration("MAX_RATE_LIMITED_WAIT", 10*time.Minute),
			Concurrency:        r.integer("DISPATCH_CONCURRENCY", 32),
		},
	}

	// Lease, provider çağrısı bitmeden dolarsa aynı mesaj başka bir worker'a
	// verilebilir (DECISIONS D7).
	if c.Delivery.LeaseDuration <= c.Delivery.ProviderTimeout {
		r.errs = append(r.errs, fmt.Errorf("LEASE_DURATION (%s) PROVIDER_TIMEOUT'tan (%s) uzun olmalı",
			c.Delivery.LeaseDuration, c.Delivery.ProviderTimeout))
	}

	return c, errors.Join(r.errs...)
}

// LogValue, config loglanırken API key'in yazılmasını engeller.
func (c Config) LogValue() slog.Value {
	key := "[unset]"
	if c.LLM.APIKey != "" {
		key = "[redacted]"
	}
	return slog.GroupValue(
		slog.String("http_addr", c.HTTPAddr),
		slog.String("log_level", c.LogLevel.String()),
		slog.String("llm_mode", string(c.LLM.Mode)),
		slog.String("llm_model", c.LLM.Model),
		slog.String("anthropic_api_key", key),
		slog.Duration("session_ttl", c.Session.TTL),
		slog.Bool("cookie_secure", c.Session.CookieSecure),
		slog.Int("rate_limit_per_sec", c.Delivery.RatePerSec),
		slog.Duration("lease_duration", c.Delivery.LeaseDuration),
		slog.Duration("provider_timeout", c.Delivery.ProviderTimeout),
	)
}

// reader, değerleri okurken oluşan hataları toplar.
type reader struct {
	getenv func(string) string
	errs   []error
}

func (r *reader) str(name, def string) string {
	if v := strings.TrimSpace(r.getenv(name)); v != "" {
		return v
	}
	return def
}

func (r *reader) duration(name string, def time.Duration) time.Duration {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		r.errs = append(r.errs, fmt.Errorf("%s: geçersiz süre %q (ör. 30s, 5m)", name, v))
		return def
	}
	return d
}

func (r *reader) integer(name string, def int) int {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		r.errs = append(r.errs, fmt.Errorf("%s: pozitif tam sayı olmalı, %q verildi", name, v))
		return def
	}
	return n
}

func (r *reader) boolean(name string, def bool) bool {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: true/false olmalı, %q verildi", name, v))
		return def
	}
	return b
}

func (r *reader) level(name string, def slog.Level) slog.Level {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	var l slog.Level
	if err := l.UnmarshalText([]byte(v)); err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: debug, info, warn veya error olmalı, %q verildi", name, v))
		return def
	}
	return l
}
