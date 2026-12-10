// Package mockprovider, SMS ve e-posta saglayicisinin sahte halidir (tasarim
// dokumani bolum 10.2, DECISIONS D30). Idempotency kayitlari bellekte tutulur;
// yeniden baslatilirsa sifirlanir.
package mockprovider

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Config mock provider'in davranis ayarlaridir. Oranlar [0,1] icinde ve
// toplamlari en fazla 1'dir: her istek icin tek bir sonuc secilir.
type Config struct {
	Addr string
	Seed uint64
	// FailRate: 503 orani.
	FailRate float64
	// RateLimitRate: 429 orani; cevapta Retry-After = RetryAfter.
	RateLimitRate float64
	RetryAfter    time.Duration
	LatencyMin    time.Duration
	LatencyMax    time.Duration
	// LostRate: accepted_response_lost orani. Mesaj kaydedilir, cevap
	// LostDelay sonra gelir (worker'in timeout'undan uzun olmali).
	LostRate  float64
	LostDelay time.Duration
	// StateFile doluysa kabul edilen idempotency key'leri bu dosyaya yazilir ve
	// acilista okunur; restart'tan sonra ayni key tekrar kabul edilmez (D77).
	StateFile string
}

// LoadConfig ayarlari getenv'den okur; hatalarin hepsi tek hatada toplanir.
func LoadConfig(getenv func(string) string) (Config, error) {
	var errs []error
	str := func(name, def string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return def
	}
	rate := func(name, def string) float64 {
		v, err := strconv.ParseFloat(str(name, def), 64)
		if err != nil || v < 0 || v > 1 {
			errs = append(errs, fmt.Errorf("%s: 0 ile 1 arasinda bir oran olmali", name))
			return 0
		}
		return v
	}
	dur := func(name, def string) time.Duration {
		d, err := time.ParseDuration(str(name, def))
		if err != nil || d < 0 {
			errs = append(errs, fmt.Errorf("%s: gecersiz sure (or. 2s, 120ms)", name))
			return 0
		}
		return d
	}
	seed, err := strconv.ParseUint(str("MOCK_SEED", "1"), 10, 64)
	if err != nil {
		errs = append(errs, errors.New("MOCK_SEED: pozitif bir tamsayi olmali"))
	}
	c := Config{
		Addr:          str("MOCK_ADDR", ":9090"),
		Seed:          seed,
		FailRate:      rate("MOCK_FAIL_RATE", "0.02"),
		RateLimitRate: rate("MOCK_RATE_LIMIT_RATE", "0.002"),
		RetryAfter:    dur("MOCK_RETRY_AFTER", "2s"),
		LatencyMin:    dur("MOCK_LATENCY_MIN", "20ms"),
		LatencyMax:    dur("MOCK_LATENCY_MAX", "120ms"),
		LostRate:      rate("MOCK_LOST_RATE", "0.002"),
		LostDelay:     dur("MOCK_LOST_DELAY", "7s"),
		StateFile:     str("MOCK_STATE_FILE", ""),
	}
	if c.FailRate+c.RateLimitRate+c.LostRate > 1 {
		errs = append(errs, errors.New("MOCK_FAIL_RATE + MOCK_RATE_LIMIT_RATE + MOCK_LOST_RATE en fazla 1 olmali"))
	}
	if c.LatencyMin > c.LatencyMax {
		errs = append(errs, errors.New("MOCK_LATENCY_MIN, MOCK_LATENCY_MAX'tan buyuk olamaz"))
	}
	return c, errors.Join(errs...)
}
