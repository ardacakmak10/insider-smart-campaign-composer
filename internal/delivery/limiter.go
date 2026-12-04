// Package delivery, gonderim worker'inin parcalaridir: kanal basina token
// bucket, backoff, provider cevabinin siniflandirilmasi, provider istemcisi
// ve dispatcher (tasarim dokumani bolum 10, DECISIONS D7-D11).
package delivery

import (
	"math"
	"time"

	"golang.org/x/time/rate"
)

// Limiter kanal basina token bucket'tir. Zaman parametre olarak gelir; sahte
// saatle beklemeden test edilir. Tek goroutine (dispatcher) kullanir.
type Limiter interface {
	// Available simdi alinabilecek tam token sayisidir.
	Available(now time.Time) int
	// Take n token harcar; n <= Available(now) olmalidir.
	Take(now time.Time, n int)
	// Next bir sonraki token'a kalan suredir (0: hemen).
	Next(now time.Time) time.Duration
}

type limiter struct {
	l    *rate.Limiter
	rate float64
}

// NewLimiter saniyede ratePerSec token ureten, en fazla burst biriktiren bir
// bucket doner. Dolu baslar: devralan dispatcher burst kadar hemen gonderebilir
// (D9).
func NewLimiter(ratePerSec, burst int, now time.Time) Limiter {
	l := rate.NewLimiter(rate.Limit(ratePerSec), burst)
	l.SetBurstAt(now, burst)
	return &limiter{l: l, rate: float64(ratePerSec)}
}

func (l *limiter) Available(now time.Time) int {
	return int(math.Floor(l.l.TokensAt(now)))
}

func (l *limiter) Take(now time.Time, n int) {
	if n > 0 {
		l.l.AllowN(now, n)
	}
}

func (l *limiter) Next(now time.Time) time.Duration {
	missing := 1 - l.l.TokensAt(now)
	if missing <= 0 {
		return 0
	}
	return time.Duration(math.Ceil(missing / l.rate * float64(time.Second)))
}
