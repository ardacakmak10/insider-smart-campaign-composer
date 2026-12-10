package delivery

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// rateLimitedTimeout: mesaj basina toplam 429 beklemesi ust siniri asti (D10).
const rateLimitedTimeout = "rate_limited_timeout"

// lockCheckEvery: lock baglantisinin canliligi en fazla bu siklikla sorulur.
const lockCheckEvery = time.Second

// DispatcherConfig bir kanalin dispatcher ayarlaridir.
type DispatcherConfig struct {
	Channel     string
	DatabaseURL string
	Delivery    config.DeliveryConfig
	// LockRetry: lock alinamazsa bir sonraki denemeye kadar bekleme (varsayilan 2s).
	LockRetry time.Duration
	// IdlePoll: claim edilecek satir yoksa bekleme (varsayilan 200ms).
	IdlePoll time.Duration
}

// Dispatcher bir kanalin tek gondericisidir (D9): advisory lock'u tutar,
// token bucket'in izin verdigi kadar satiri claim eder ve goroutine havuzunda
// gonderir. Tick tek adimdir; testler sahte saatle Tick cagirir.
type Dispatcher struct {
	cfg   DispatcherConfig
	store repository.DeliveryStore
	p     Provider
	lim   Limiter
	clk   clock.Clock
	m     *Metrics
	log   *slog.Logger
	rnd   func() float64

	lock      *repository.ChannelLock
	lastCheck time.Time
	sem       chan struct{}
	wg        sync.WaitGroup

	mu          sync.Mutex
	pausedUntil time.Time
	// limited art arda gelen 429 sayisidir; basarili gonderimde sifirlanir.
	// Retry-After yoksa bekleme bununla buyur (satirin attempts'i 429'da geri alinir).
	limited int
}

func NewDispatcher(cfg DispatcherConfig, store repository.DeliveryStore, p Provider, lim Limiter,
	clk clock.Clock, m *Metrics, log *slog.Logger, rnd func() float64) *Dispatcher {
	if cfg.LockRetry <= 0 {
		cfg.LockRetry = 2 * time.Second
	}
	if cfg.IdlePoll <= 0 {
		cfg.IdlePoll = 200 * time.Millisecond
	}
	return &Dispatcher{cfg: cfg, store: store, p: p, lim: lim, clk: clk, m: m,
		log: log.With("channel", cfg.Channel), rnd: rnd, sem: make(chan struct{}, max(cfg.Delivery.Concurrency, 1))}
}

// Tick bir adimdir ve bir sonraki adima kadar beklenecek sureyi doner.
func (d *Dispatcher) Tick(ctx context.Context) (time.Duration, error) {
	now := d.clk.Now()
	if d.lock == nil {
		l, ok, err := repository.TryChannelLock(ctx, d.cfg.DatabaseURL, d.cfg.Channel)
		if err != nil {
			return d.cfg.LockRetry, err
		}
		if !ok {
			return d.cfg.LockRetry, nil
		}
		d.lock, d.lastCheck = l, now
		d.log.Info("kanalin dispatcher'i oldu")
		// Onceki sahibin 429 duraklamasi bellekteydi; DB'deki kayittan devam edilir.
		until, err := d.store.PausedUntil(ctx, d.cfg.Channel)
		if err != nil {
			// Duraklama okunamadan claim edilmez: lock birakilir, sonraki adim bastan dener.
			_ = d.lock.Release(context.WithoutCancel(ctx))
			d.lock = nil
			return d.cfg.LockRetry, err
		}
		d.pause(until)
	} else if now.Sub(d.lastCheck) >= lockCheckEvery {
		if err := d.lock.Alive(ctx); err != nil {
			// Baglanti koptuysa lock sunucuda dustu; baska bir worker almis olabilir.
			d.log.Warn("lock kaybedildi; claim durdu", "error", err)
			_ = d.lock.Release(context.WithoutCancel(ctx))
			d.lock = nil
			return d.cfg.LockRetry, nil
		}
		d.lastCheck = now
	}
	if wait := d.paused(now); wait > 0 {
		return wait, nil
	}
	free := cap(d.sem) - len(d.sem)
	avail := d.lim.Available(now)
	n := min(free, avail)
	if n <= 0 {
		if avail <= 0 {
			return d.lim.Next(now), nil
		}
		return d.cfg.IdlePoll, nil
	}
	// Claim lock'u ayni transaction'da dogrular: lock baglantisi koptuysa
	// Alive kontrolunu beklemeden hicbir satir alinmaz (D9).
	rows, skipped, err := d.store.ClaimHeld(ctx, d.lock.PID(), d.cfg.Channel, now, d.cfg.Delivery.LeaseDuration, n)
	if err != nil {
		return d.cfg.IdlePoll, err
	}
	d.m.count(d.cfg.Channel, domain.DeliverySkippedNoConsent, skipped)
	d.lim.Take(now, len(rows))
	for _, r := range rows {
		d.sem <- struct{}{}
		d.wg.Add(1)
		go func() {
			defer func() { <-d.sem; d.wg.Done() }()
			// Kapanista suren gonderim yarida kesilmez; provider'in kendi timeout'u vardir.
			d.send(context.WithoutCancel(ctx), r)
		}()
	}
	if len(rows) == 0 {
		return d.cfg.IdlePoll, nil
	}
	return 0, nil
}

// Wait havuzdaki gonderimler bitene kadar bekler.
func (d *Dispatcher) Wait() { d.wg.Wait() }

// Close lock'u birakir. Once Wait cagrilmalidir.
func (d *Dispatcher) Close() {
	if d.lock != nil {
		_ = d.lock.Release(context.Background())
		d.lock = nil
	}
}

// Run ctx bitene kadar Tick'leri gercek zamanla calistirir. Bitince yeni
// claim yapilmaz; havuz beklenir ve lock birakilir.
func (d *Dispatcher) Run(ctx context.Context) {
	defer func() {
		d.Wait()
		d.Close()
	}()
	for {
		wait, err := d.Tick(ctx)
		if err != nil && ctx.Err() == nil {
			d.log.Error("dispatcher adimi basarisiz", "error", err)
		}
		if wait <= 0 {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func (d *Dispatcher) paused(now time.Time) time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.pausedUntil.Sub(now)
}

// rateLimitedWait 429 sonrasi kanal beklemesidir. Retry-After varsa ust
// sinirla kirpilir; yoksa art arda 429 sayisiyla backoff buyur. Her durumda en
// az BackoffBase beklenir: Retry-After: 0 kanali bos donguye sokmaz ve bekleme
// MaxRateLimitedWait butcesinden duser.
func (d *Dispatcher) rateLimitedWait(o Outcome) time.Duration {
	cfg := d.cfg.Delivery
	d.mu.Lock()
	d.limited++
	n := d.limited
	d.mu.Unlock()
	wait := Backoff(n, cfg.BackoffBase, cfg.BackoffMax, d.rnd)
	if o.HasRetryAfter {
		wait = min(o.RetryAfter, cfg.RetryAfterCap)
	}
	return max(wait, cfg.BackoffBase)
}

func (d *Dispatcher) sentOK() {
	d.mu.Lock()
	d.limited = 0
	d.mu.Unlock()
}

func (d *Dispatcher) pause(until time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if until.After(d.pausedUntil) {
		d.pausedUntil = until
	}
}

func mask(channel, to string) string {
	if channel == domain.ChannelEmail {
		return domain.MaskEmail(to)
	}
	return domain.MaskPhone(to)
}

// send bir satiri gonderir ve sonucu lease sahibi olarak yazar (D7, D10).
func (d *Dispatcher) send(ctx context.Context, r repository.Claimed) {
	log := d.log.With("campaign_id", r.CampaignID, "delivery_id", r.ID, "attempt", r.Attempts)
	start := d.clk.Now()
	o := d.p.Send(ctx, Message{ID: r.ID, Channel: r.Channel, To: r.To, Subject: r.Subject, Body: r.Body})
	now := d.clk.Now()
	d.m.observe(r.Channel, now.Sub(start))
	cfg := d.cfg.Delivery

	var ok bool
	var err error
	status := ""
	switch o.Kind {
	case KindSent:
		d.sentOK()
		ok, err = d.store.MarkSent(ctx, r.ID, r.ClaimID, o.MessageID, now)
		status = domain.DeliverySent
		log.Debug("gonderildi")
	case KindPermanent:
		ok, err = d.store.MarkFailed(ctx, r.ID, r.ClaimID, o.Code, o.Message, now)
		status = domain.DeliveryFailed
		log.Info("kalici hata; tekrar denenmeyecek", "code", o.Code, "to", mask(r.Channel, r.To))
	case KindRetry:
		if r.Attempts >= cfg.MaxAttempts {
			// Zaman asiminda istek saglayiciya ulasmis olabilir: teslimi belirsiz (D76).
			if o.Code == codeTimeout {
				ok, err = d.store.MarkUnknown(ctx, r.ID, r.ClaimID, o.Code, o.Message, now)
				status = domain.DeliveryUnknown
				log.Info("deneme hakki bitti; teslimi belirsiz", "code", o.Code, "to", mask(r.Channel, r.To))
				break
			}
			ok, err = d.store.MarkFailed(ctx, r.ID, r.ClaimID, o.Code, o.Message, now)
			status = domain.DeliveryFailed
			log.Info("deneme hakki bitti", "code", o.Code, "to", mask(r.Channel, r.To))
			break
		}
		next := now.Add(Backoff(r.Attempts, cfg.BackoffBase, cfg.BackoffMax, d.rnd))
		ok, err = d.store.MarkRetry(ctx, r.ID, r.ClaimID, next, o.Code, o.Message, now)
		status = "retry"
		log.Info("tekrar denenecek", "code", o.Code, "next_attempt_at", next)
	case KindRateLimited:
		wait := d.rateLimitedWait(o)
		until := now.Add(wait)
		d.pause(until)
		d.m.markRateLimited(r.Channel)
		if perr := d.store.Pause429(ctx, r.Channel, until, wait.Milliseconds(), now); perr != nil {
			log.Error("kanal durumu yazilamadi", "error", perr)
		}
		if time.Duration(r.RateLimitedWaitMs)*time.Millisecond+wait > cfg.MaxRateLimitedWait {
			ok, err = d.store.MarkFailed(ctx, r.ID, r.ClaimID, rateLimitedTimeout,
				"toplam hiz siniri beklemesi ust siniri asti", now)
			status = domain.DeliveryFailed
			log.Info("429 bekleme ust siniri asildi", "to", mask(r.Channel, r.To))
			break
		}
		ok, err = d.store.Reschedule429(ctx, r.ID, r.ClaimID, until, wait.Milliseconds(), now)
		status = "rate_limited"
		log.Info("429: kanal duraklatildi", "paused_until", until)
	}
	switch {
	case err != nil:
		// Satir in_flight kalir; lease dolunca yeniden claim edilir.
		log.Error("sonuc yazilamadi", "error", err)
	case !ok:
		log.Warn("lease baska bir claim'e gecmis; sonuc atildi", "outcome", status)
	default:
		d.m.count(r.Channel, status, 1)
	}
}
