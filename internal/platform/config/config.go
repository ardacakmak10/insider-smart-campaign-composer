// Package config, uygulama ayarlarini ortam degiskenlerinden okur ve dogrular.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// LLMMode, LLM cagrilarinin gercek API'ye mi mock'a mi gittigini belirtir.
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
	Auth        AuthConfig
	Seed        SeedConfig
	Delivery    DeliveryConfig
	// Location: yas hesabinda "bugun"u belirleyen saat dilimi (TIMEZONE).
	Location *time.Location
}

// DefaultDemoPassword: SEED_DEMO_PASSWORD verilmezse demo hesaplarinin sifresi.
// README'de yazar; arayuz da (web/src/stores/config.ts) ayni sabiti gosterir.
const DefaultDemoPassword = "demo1234"

// SeedConfig: DemoPassword tum demo hesaplarinin sifresidir. LogValue'ya
// bilerek yazilmaz.
type SeedConfig struct {
	DemoPassword string
}

// AuthConfig, giris ayarlaridir. LoginAttemptsPerMin: IP basina dakikada
// izin verilen giris denemesi (tasarim dokumani bolum 12).
type AuthConfig struct {
	LoginAttemptsPerMin int
}

// LLMConfig, LLM ayarlaridir (tasarim dokumani bolum 9.6, D16).
// MaxRetries yalnizca SDK'nin retry sayisidir; ustune retry yazilmaz.
type LLMConfig struct {
	APIKey         string
	Model          string
	Mode           LLMMode
	SegmentEffort  string
	ContentEffort  string
	MaxRetries     int
	Timeout        time.Duration
	ServerFallback bool
}

var efforts = []string{"low", "medium", "high", "xhigh", "max"}

type SessionConfig struct {
	TTL          time.Duration
	CookieSecure bool
}

// DeliveryConfig, gonderim worker'inin ayarlaridir (tasarim dokumani bolum 10).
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
	// SchedulePoll: zamanlanmis kampanyalarin kontrol araligi (D44).
	SchedulePoll time.Duration
	// ProviderURL: SMS/e-posta saglayicisinin adresi (compose'ta mock-provider).
	ProviderURL string
}

// Load, ayarlari getenv'den okur. Eksik degerler icin varsayilanlar kullanilir;
// hatali degerlerin hepsi tek bir hatada toplanir.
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
			APIKey:         key,
			Model:          r.str("ANTHROPIC_MODEL", "claude-opus-5-5"),
			Mode:           mode,
			SegmentEffort:  r.oneOf("LLM_SEGMENT_EFFORT", "low", efforts),
			ContentEffort:  r.oneOf("LLM_CONTENT_EFFORT", "medium", efforts),
			MaxRetries:     r.between("LLM_MAX_RETRIES", 2, 0, 5),
			Timeout:        r.duration("LLM_TIMEOUT", 120*time.Second),
			ServerFallback: r.boolean("ANTHROPIC_SERVER_FALLBACK", false),
		},
		Session: SessionConfig{
			TTL:          r.duration("SESSION_TTL", 8*time.Hour),
			CookieSecure: r.boolean("COOKIE_SECURE", false),
		},
		Auth: AuthConfig{
			LoginAttemptsPerMin: r.integer("LOGIN_ATTEMPTS_PER_MIN", 10),
		},
		Seed: SeedConfig{
			DemoPassword: r.str("SEED_DEMO_PASSWORD", DefaultDemoPassword),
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
			SchedulePoll:       r.duration("SCHEDULE_POLL", 5*time.Second),
			ProviderURL:        r.httpURL("PROVIDER_URL", "http://mock-provider:9090"),
		},
		Location: r.location("TIMEZONE", "Europe/Istanbul"),
	}

	// Lease, provider cagrisi bitmeden dolarsa ayni mesaj baska bir worker'a
	// verilebilir (DECISIONS D7).
	if c.Delivery.LeaseDuration <= c.Delivery.ProviderTimeout {
		r.errs = append(r.errs, fmt.Errorf("LEASE_DURATION (%s) PROVIDER_TIMEOUT'tan (%s) uzun olmali",
			c.Delivery.LeaseDuration, c.Delivery.ProviderTimeout))
	}

	return c, errors.Join(r.errs...)
}

// LogValue, config loglanirken API key'in yazilmasini engeller.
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
		slog.String("llm_segment_effort", c.LLM.SegmentEffort),
		slog.String("llm_content_effort", c.LLM.ContentEffort),
		slog.Int("llm_max_retries", c.LLM.MaxRetries),
		slog.String("llm_timeout", c.LLM.Timeout.String()),
		slog.Bool("llm_server_fallback", c.LLM.ServerFallback),
		slog.String("session_ttl", c.Session.TTL.String()),
		slog.Bool("cookie_secure", c.Session.CookieSecure),
		slog.Int("login_attempts_per_min", c.Auth.LoginAttemptsPerMin),
		slog.Int("rate_limit_per_sec", c.Delivery.RatePerSec),
		slog.String("lease_duration", c.Delivery.LeaseDuration.String()),
		slog.String("provider_timeout", c.Delivery.ProviderTimeout.String()),
		slog.String("provider_url", c.Delivery.ProviderURL),
		slog.String("schedule_poll", c.Delivery.SchedulePoll.String()),
		slog.String("timezone", c.Location.String()),
	)
}

// reader, degerleri okurken olusan hatalari toplar.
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
		r.errs = append(r.errs, fmt.Errorf("%s: gecersiz sure %q (or. 30s, 5m)", name, v))
		return def
	}
	return d
}

func (r *reader) httpURL(name, def string) string {
	v := r.str(name, def)
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		r.errs = append(r.errs, fmt.Errorf("%s: gecersiz adres %q (or. http://mock-provider:9090)", name, v))
		return def
	}
	return v
}

func (r *reader) integer(name string, def int) int {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		r.errs = append(r.errs, fmt.Errorf("%s: pozitif tam sayi olmali, %q verildi", name, v))
		return def
	}
	return n
}

// between [min, max] araligindaki bir tam sayiyi okur (0 olabilir).
func (r *reader) between(name string, def, min, max int) int {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		r.errs = append(r.errs, fmt.Errorf("%s: %d ile %d arasinda tam sayi olmali, %q verildi", name, min, max, v))
		return def
	}
	return n
}

// oneOf izinli degerlerden birini okur.
func (r *reader) oneOf(name, def string, allowed []string) string {
	v := r.str(name, def)
	if !slices.Contains(allowed, v) {
		r.errs = append(r.errs, fmt.Errorf("%s: %s olmali, %q verildi", name, strings.Join(allowed, ", "), v))
		return def
	}
	return v
}

func (r *reader) boolean(name string, def bool) bool {
	v := strings.TrimSpace(r.getenv(name))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: true/false olmali, %q verildi", name, v))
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
		r.errs = append(r.errs, fmt.Errorf("%s: debug, info, warn veya error olmali, %q verildi", name, v))
		return def
	}
	return l
}

// location IANA saat dilimi adini yukler (or. Europe/Istanbul). Saat dilimi
// verisi binary'ye gomuludur (cmd/scc: time/tzdata).
func (r *reader) location(name, def string) *time.Location {
	v := r.str(name, def)
	loc, err := time.LoadLocation(v)
	if err != nil {
		r.errs = append(r.errs, fmt.Errorf("%s: bilinmeyen saat dilimi %q (or. Europe/Istanbul, UTC)", name, v))
		fallback, _ := time.LoadLocation(def)
		return fallback
	}
	return loc
}
