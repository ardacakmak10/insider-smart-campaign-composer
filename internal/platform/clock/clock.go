// Package clock, zamanı inject edilebilir hale getirir. SQL now() kullanmaz;
// zaman her zaman buradan parametre olarak gelir (DECISIONS D27).
package clock

import (
	"sync"
	"time"
)

type Clock interface {
	Now() time.Time
}

// System, gerçek saattir; her zaman UTC döner.
type System struct{}

func (System) Now() time.Time { return time.Now().UTC() }

// Fake, testler için elle ilerletilen saattir. Eşzamanlı kullanıma güvenlidir.
type Fake struct {
	mu sync.Mutex
	t  time.Time
}

func NewFake(t time.Time) *Fake { return &Fake{t: t} }

func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = t
}

func (f *Fake) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = f.t.Add(d)
}
