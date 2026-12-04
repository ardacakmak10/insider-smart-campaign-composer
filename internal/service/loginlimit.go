package service

import (
	"sync"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

// LoginLimiter, IP basina giris denemelerini 1 dakikalik sabit pencerelerle
// sinirlar. Sayaclar bellekte tutulur; api yeniden baslarsa sifirlanir
// (tasarim dokumani bolum 12).
type LoginLimiter struct {
	perMin int
	clk    clock.Clock

	mu      sync.Mutex
	windows map[string]*loginWindow
}

type loginWindow struct {
	start time.Time
	count int
}

const loginWindowSize = time.Minute

func NewLoginLimiter(perMin int, clk clock.Clock) *LoginLimiter {
	return &LoginLimiter{perMin: perMin, clk: clk, windows: map[string]*loginWindow{}}
}

// Allow, bu IP'den bir deneme daha yapilabiliyorsa true doner ve denemeyi sayar.
// Reddedilirse pencerenin bitmesine kalan sureyi doner.
func (l *LoginLimiter) Allow(ip string) (bool, time.Duration) {
	now := l.clk.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	// Suresi gecmis pencereler temizlenir; harita surekli buyumez.
	for k, w := range l.windows {
		if now.Sub(w.start) >= loginWindowSize {
			delete(l.windows, k)
		}
	}

	w, ok := l.windows[ip]
	if !ok {
		w = &loginWindow{start: now}
		l.windows[ip] = w
	}
	if w.count >= l.perMin {
		return false, w.start.Add(loginWindowSize).Sub(now)
	}
	w.count++
	return true, 0
}
