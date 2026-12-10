package delivery_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/mockprovider"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

const step = 10 * time.Millisecond

type world struct {
	url       string
	pool      *pgxpool.Pool
	clk       *clock.Fake
	campaigns repository.CampaignStore
	store     repository.DeliveryStore
	provider  *mockprovider.Server
	provURL   string
	logs      *syncBuffer
	campaign  domain.Campaign
	owner     int64

	rnd func() float64 // jitter source of new dispatchers; nil: always 0

	mu   sync.Mutex
	hits []hit // every request the provider decided on (not invalid recipients, not duplicates)
}

type hit struct {
	key string
	at  time.Time
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func deliveryConfig() config.DeliveryConfig {
	return config.DeliveryConfig{
		RatePerSec: 100, Burst: 10, ProviderTimeout: 200 * time.Millisecond, LeaseDuration: time.Second,
		MaxAttempts: 3, BackoffBase: 100 * time.Millisecond, BackoffMax: time.Second,
		RetryAfterCap: 5 * time.Second, MaxRateLimitedWait: 10 * time.Second, Concurrency: 10,
	}
}

// newWorld seeds n sms customers, an sms campaign approved by mehmet and
// started, and an in-process mock provider on the fake clock.
func newWorld(t *testing.T, n int) *world {
	t.Helper()
	ctx := context.Background()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	clk := clock.NewFake(t0)
	w := &world{url: url, pool: pool, clk: clk, campaigns: repository.NewCampaignStore(pool),
		store: repository.NewDeliveryStore(pool), logs: &syncBuffer{}}

	var approver int64
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO users (email, name, password_hash, roles, created_at)
		VALUES ('ayse@demo', 'Ayse', 'h', '{editor}', $1) RETURNING id`, t0).Scan(&w.owner))
	require.NoError(t, pool.QueryRow(ctx, `INSERT INTO users (email, name, password_hash, roles, created_at)
		VALUES ('mehmet@demo', 'Mehmet', 'h', '{approver}', $1) RETURNING id`, t0).Scan(&approver))
	_, err := pool.Exec(ctx, `INSERT INTO customers (id, first_name, last_name, email, phone, city, birth_date,
			language, created_at, sms_consent, email_consent, consent_updated_at)
		SELECT g, 'Ali', 'Musteri', 'c' || g || '@example.com', '+90533' || lpad(g::text, 7, '0'), 'Ankara',
			'1990-01-01', 'tr', $1, true, true, $1 FROM generate_series(1, $2::int) g`, t0, n)
	require.NoError(t, err)

	c, err := w.campaigns.Create(ctx, domain.Campaign{CreatedBy: w.owner, Channels: []string{"sms"}, Brief: "b"},
		repository.NewEvent{ActorID: w.owner, Type: domain.EventCreated}, t0)
	require.NoError(t, err)
	seg := `{"conditions":[{"kind":"attribute","field":"language","op":"eq","value":"tr"}]}`
	c.Segment = json.RawMessage(seg)
	body := "Merhaba"
	c.EnsureContent("tr").SMSBody = &body
	c.Status = domain.StatusPendingApproval
	c, err = w.campaigns.Save(ctx, c, c.Version, domain.StatusDraft, repository.NewEvent{ActorID: w.owner, Type: domain.EventSubmitted}, t0)
	require.NoError(t, err)
	v, errs := segment.Parse([]byte(seg))
	require.Empty(t, errs)
	c, err = w.campaigns.Approve(ctx, repository.ApproveInput{ID: c.ID, Actor: approver, Version: c.Version, At: t0,
		Channels: c.Channels, Audience: segment.Compile(v, t0, time.UTC),
		Render: func(r repository.Recipient) (repository.NewDelivery, error) {
			return repository.NewDelivery{CustomerID: r.CustomerID, Channel: r.Channel, To: r.To, Body: "Merhaba " + r.FirstName}, nil
		}})
	require.NoError(t, err)
	w.campaign, err = w.campaigns.Start(ctx, c.ID, approver, t0)
	require.NoError(t, err)

	w.provider = mockprovider.New(mockprovider.Config{Seed: 1, LostDelay: 400 * time.Millisecond}, clk,
		slog.New(slog.NewJSONHandler(io.Discard, nil)))
	w.setOverride(nil)
	ts := httptest.NewServer(w.provider)
	t.Cleanup(ts.Close)
	w.provURL = ts.URL
	return w
}

// setOverride records every decided request and then applies o (nil: accept).
func (w *world) setOverride(o mockprovider.Override) {
	w.provider.SetOverride(func(channel, key, to string) (mockprovider.Action, bool) {
		w.mu.Lock()
		w.hits = append(w.hits, hit{key: key, at: w.clk.Now()})
		w.mu.Unlock()
		if o != nil {
			if a, ok := o(channel, key, to); ok {
				return a, true
			}
		}
		return mockprovider.Action{Status: http.StatusAccepted}, true
	})
}

func (w *world) hitsFor(key string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, h := range w.hits {
		if h.key == key {
			n++
		}
	}
	return n
}

func (w *world) dispatcher(t *testing.T, cfg config.DeliveryConfig, store repository.DeliveryStore) *delivery.Dispatcher {
	t.Helper()
	if store == nil {
		store = w.store
	}
	rnd := w.rnd
	if rnd == nil {
		rnd = func() float64 { return 0 }
	}
	d := delivery.NewDispatcher(delivery.DispatcherConfig{Channel: domain.ChannelSMS, DatabaseURL: w.url, Delivery: cfg,
		LockRetry: 50 * time.Millisecond, IdlePoll: step},
		store, delivery.NewHTTPProvider(w.provURL, cfg.ProviderTimeout, w.clk),
		delivery.NewLimiter(cfg.RatePerSec, cfg.Burst, w.clk.Now()), w.clk,
		delivery.NewMetrics(prometheus.NewRegistry(), store, w.clk),
		slog.New(slog.NewJSONHandler(w.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		rnd)
	t.Cleanup(d.Close)
	return d
}

// tick runs one dispatcher step, waits for its sends and advances the clock.
func (w *world) tick(t *testing.T, d *delivery.Dispatcher) {
	t.Helper()
	_, err := d.Tick(context.Background())
	require.NoError(t, err)
	d.Wait()
	w.clk.Advance(step)
}

// runUntilDone ticks until the campaign completes or limit fake time passes.
func (w *world) runUntilDone(t *testing.T, d *delivery.Dispatcher, limit time.Duration) {
	t.Helper()
	end := w.clk.Now().Add(limit)
	for w.clk.Now().Before(end) {
		w.tick(t, d)
		done, err := w.store.CompleteFinished(context.Background(), w.clk.Now())
		require.NoError(t, err)
		if len(done) > 0 {
			return
		}
	}
	t.Fatalf("campaign not completed within %s: %v", limit, w.statuses(t))
}

func (w *world) statuses(t *testing.T) map[string]int {
	t.Helper()
	rows, err := w.pool.Query(context.Background(), `SELECT status, count(*) FROM deliveries GROUP BY status`)
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		require.NoError(t, rows.Scan(&s, &n))
		out[s] = n
	}
	return out
}

func (w *world) campaignStatus(t *testing.T) string {
	t.Helper()
	c, err := w.campaigns.Get(context.Background(), w.campaign.ID)
	require.NoError(t, err)
	return c.Status
}

func (w *world) sent(t *testing.T) []mockprovider.Message {
	t.Helper()
	resp, err := http.Get(w.provURL + "/sent")
	require.NoError(t, err)
	defer resp.Body.Close()
	var out struct {
		Messages []mockprovider.Message `json:"messages"`
	}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	return out.Messages
}

type row struct {
	id, status, code string
	attempts         int
	waitMs           int64
}

func (w *world) firstRow(t *testing.T) row {
	t.Helper()
	var r row
	require.NoError(t, w.pool.QueryRow(context.Background(), `SELECT id::text, status, coalesce(last_error_code, ''),
		attempts, rate_limited_wait_ms FROM deliveries ORDER BY customer_id LIMIT 1`).
		Scan(&r.id, &r.status, &r.code, &r.attempts, &r.waitMs))
	return r
}

// D11: no 1 s window holds more than rate + burst; everything is sent and the campaign completes.
func TestDispatcher_RateNeverExceeded(t *testing.T) {
	w := newWorld(t, 600)
	cfg := deliveryConfig()
	d := w.dispatcher(t, cfg, nil)
	w.runUntilDone(t, d, 10*time.Second)

	assert.Equal(t, map[string]int{"sent": 600}, w.statuses(t))
	assert.Equal(t, domain.StatusCompleted, w.campaignStatus(t))
	msgs := w.sent(t)
	require.Len(t, msgs, 600)
	for i := range msgs {
		j := i
		for j < len(msgs) && msgs[j].ReceivedAt.Sub(msgs[i].ReceivedAt) < time.Second {
			j++
		}
		if !assert.LessOrEqual(t, j-i, cfg.RatePerSec+cfg.Burst, "window at %s", msgs[i].ReceivedAt.Sub(t0)) {
			return
		}
	}
	last := msgs[len(msgs)-1].ReceivedAt.Sub(t0)
	assert.GreaterOrEqual(t, last, 5800*time.Millisecond, "600 messages at 100/s take about 6 s")
}

// lossyStore drops the first MarkSent: the worker "crashes" after the provider accepted.
type lossyStore struct {
	repository.DeliveryStore
	mu      sync.Mutex
	dropped bool
}

func (s *lossyStore) MarkSent(ctx context.Context, id, claimID, messageID string, now time.Time) (bool, error) {
	s.mu.Lock()
	drop := !s.dropped
	s.dropped = true
	s.mu.Unlock()
	if drop {
		return false, nil
	}
	return s.DeliveryStore.MarkSent(ctx, id, claimID, messageID, now)
}

// D11: provider accepts, the result is never written, the lease expires, the
// row is claimed again and the provider does not send it a second time.
func TestDispatcher_CrashAfterAcceptNoDuplicate(t *testing.T) {
	w := newWorld(t, 1)
	cfg := deliveryConfig()
	d := w.dispatcher(t, cfg, &lossyStore{DeliveryStore: w.store})
	w.tick(t, d)
	assert.Equal(t, map[string]int{"in_flight": 1}, w.statuses(t), "the result was lost")
	w.runUntilDone(t, d, 3*time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "sent", r.status)
	assert.Equal(t, 2, r.attempts)
	assert.Len(t, w.sent(t), 1, "accepted once")
}

// D30: accepted_response_lost: the message shows up once.
func TestDispatcher_LostResponseSentOnce(t *testing.T) {
	w := newWorld(t, 1)
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) { return mockprovider.Action{Lost: true}, true })
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, 3*time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "sent", r.status)
	assert.Equal(t, 2, r.attempts, "the timeout was retried with the same key")
	assert.Len(t, w.sent(t), 1)
}

// D10, D11: a 429 stops the whole channel for Retry-After.
func TestDispatcher_429PausesChannel(t *testing.T) {
	w := newWorld(t, 5)
	var once sync.Once
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		limited := false
		once.Do(func() { limited = true })
		return mockprovider.Action{Status: http.StatusTooManyRequests, RetryAfter: "3"}, limited
	})
	cfg := deliveryConfig()
	cfg.Burst = 1
	d := w.dispatcher(t, cfg, nil)
	w.tick(t, d)
	for w.clk.Now().Before(t0.Add(3 * time.Second)) {
		w.tick(t, d)
	}
	w.mu.Lock()
	assert.Len(t, w.hits, 1, "nothing is sent while the channel is paused")
	w.mu.Unlock()

	var paused, last time.Time
	var ms, count int64
	require.NoError(t, w.pool.QueryRow(context.Background(), `SELECT paused_until, last_429_at, last_retry_after_ms,
		rescheduled_count FROM channel_status WHERE channel = 'sms'`).Scan(&paused, &last, &ms, &count))
	assert.True(t, paused.Equal(t0.Add(3*time.Second)))
	assert.True(t, last.Equal(t0))
	assert.Equal(t, int64(3000), ms)
	assert.Equal(t, int64(1), count)

	w.runUntilDone(t, d, 2*time.Second)
	assert.Equal(t, map[string]int{"sent": 5}, w.statuses(t))
	var attempts int
	var waitMs int64
	require.NoError(t, w.pool.QueryRow(context.Background(), `SELECT attempts, rate_limited_wait_ms FROM deliveries
		WHERE rate_limited_wait_ms > 0`).Scan(&attempts, &waitMs))
	assert.Equal(t, 1, attempts, "the 429 did not use up an attempt")
	assert.Equal(t, int64(3000), waitMs)
}

func TestDispatcher_Continuous429TimesOut(t *testing.T) {
	w := newWorld(t, 1)
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		return mockprovider.Action{Status: http.StatusTooManyRequests, RetryAfter: "2"}, true
	})
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, 20*time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "failed", r.status)
	assert.Equal(t, "rate_limited_timeout", r.code)
	assert.Equal(t, int64(10000), r.waitMs, "five 2 s waits fit in MaxRateLimitedWait; the sixth does not")
	assert.Equal(t, 6, w.hitsFor(r.id))
}

// Final review, Important 1: Retry-After: 0 must not loop forever; every 429
// waits at least BackoffBase and that wait counts toward MaxRateLimitedWait.
func TestDispatcher_429RetryAfterZeroStillTimesOut(t *testing.T) {
	w := newWorld(t, 1)
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		return mockprovider.Action{Status: http.StatusTooManyRequests, RetryAfter: "0"}, true
	})
	cfg := deliveryConfig()
	cfg.MaxRateLimitedWait = time.Second
	d := w.dispatcher(t, cfg, nil)
	w.runUntilDone(t, d, 20*time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "failed", r.status)
	assert.Equal(t, "rate_limited_timeout", r.code)
	assert.Equal(t, int64(1000), r.waitMs, "ten waits of BackoffBase (100 ms) fill the 1 s budget")
	assert.Equal(t, 11, w.hitsFor(r.id))
}

// Final review, Important 1: without Retry-After, consecutive 429s on a
// channel back off further each time instead of retrying at the same pace.
func TestDispatcher_429WithoutHeaderBacksOffFurther(t *testing.T) {
	w := newWorld(t, 1)
	w.rnd = func() float64 { return 0.5 }
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		return mockprovider.Action{Status: http.StatusTooManyRequests}, true
	})
	cfg := deliveryConfig()
	cfg.MaxRateLimitedWait = time.Minute
	d := w.dispatcher(t, cfg, nil)
	for w.clk.Now().Before(t0.Add(3 * time.Second)) {
		w.tick(t, d)
	}
	w.mu.Lock()
	hits := append([]hit(nil), w.hits...)
	w.mu.Unlock()
	require.GreaterOrEqual(t, len(hits), 5)
	var gaps []time.Duration
	for i := 1; i < len(hits); i++ {
		gaps = append(gaps, hits[i].at.Sub(hits[i-1].at))
	}
	for i := 1; i < len(gaps); i++ {
		assert.GreaterOrEqual(t, gaps[i], gaps[i-1], "gaps never shrink: %v", gaps)
	}
	assert.GreaterOrEqual(t, gaps[3], 3*gaps[0], "the wait grows: %v", gaps)
	assert.GreaterOrEqual(t, gaps[0], cfg.BackoffBase, "at least BackoffBase: %v", gaps)
}

// Final review, Minor 1: a Retry-After above RetryAfterCap pauses for the cap.
func TestDispatcher_429RetryAfterClippedToCap(t *testing.T) {
	w := newWorld(t, 1)
	var once sync.Once
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		limited := false
		once.Do(func() { limited = true })
		return mockprovider.Action{Status: http.StatusTooManyRequests, RetryAfter: "3600"}, limited
	})
	cfg := deliveryConfig()
	d := w.dispatcher(t, cfg, nil)
	w.tick(t, d)
	var paused time.Time
	require.NoError(t, w.pool.QueryRow(context.Background(),
		`SELECT paused_until FROM channel_status WHERE channel = 'sms'`).Scan(&paused))
	assert.True(t, paused.Equal(t0.Add(cfg.RetryAfterCap)), "paused until %s", paused)
	assert.Equal(t, int64(cfg.RetryAfterCap/time.Millisecond), w.firstRow(t).waitMs)
}

func TestDispatcher_Permanent4xxNoRetry(t *testing.T) {
	w := newWorld(t, 1)
	_, err := w.pool.Exec(context.Background(), `UPDATE deliveries SET recipient = $1`, domain.InvalidPhonePrefix+"1234567")
	require.NoError(t, err)
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "failed", r.status)
	assert.Equal(t, "http_400", r.code)
	assert.Equal(t, 1, r.attempts)
	assert.Empty(t, w.sent(t))
}

func TestDispatcher_5xxRetriesThenFails(t *testing.T) {
	w := newWorld(t, 1)
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		return mockprovider.Action{Status: http.StatusServiceUnavailable}, true
	})
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, 3*time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "failed", r.status)
	assert.Equal(t, "http_503", r.code)
	assert.Equal(t, 3, r.attempts)
	assert.Equal(t, 3, w.hitsFor(r.id))
}

// Review Focus 2.
func TestDispatcher_StopDuringFlightFinishesInFlight(t *testing.T) {
	w := newWorld(t, 20)
	release := make(chan struct{})
	w.setOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		<-release
		return mockprovider.Action{}, false
	})
	cfg := deliveryConfig()
	cfg.Burst, cfg.Concurrency = 5, 5
	d := w.dispatcher(t, cfg, nil)
	_, err := d.Tick(context.Background())
	require.NoError(t, err)
	require.Eventually(t, func() bool { return w.statuses(t)["in_flight"] == 5 }, 2*time.Second, 10*time.Millisecond)

	_, err = w.campaigns.Stop(context.Background(), w.campaign.ID, w.owner, w.clk.Now())
	require.NoError(t, err)
	close(release)
	d.Wait()
	for range 50 {
		w.tick(t, d)
	}
	done, err := w.store.CompleteFinished(context.Background(), w.clk.Now())
	require.NoError(t, err)
	assert.Empty(t, done)
	assert.Equal(t, map[string]int{"sent": 5, "cancelled": 15}, w.statuses(t))
	assert.Equal(t, domain.StatusStopped, w.campaignStatus(t))
	assert.Len(t, w.sent(t), 5)
}

func TestDispatcher_WithdrawnConsentSkipped(t *testing.T) {
	w := newWorld(t, 3)
	_, err := w.pool.Exec(context.Background(), `UPDATE customers SET sms_consent = false WHERE id = 1`)
	require.NoError(t, err)
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, time.Second)
	assert.Equal(t, map[string]int{"sent": 2, "skipped_no_consent": 1}, w.statuses(t))
	for _, m := range w.sent(t) {
		assert.NotEqual(t, "+905330000001", m.To)
	}
}

func TestDispatcher_TwoDispatchersOneSender(t *testing.T) {
	w := newWorld(t, 30)
	cfg := deliveryConfig()
	d1 := w.dispatcher(t, cfg, nil)
	d2 := w.dispatcher(t, cfg, nil)
	w.tick(t, d1)
	before := len(w.sent(t))
	for range 20 {
		w.tick(t, d2)
	}
	assert.Equal(t, before, len(w.sent(t)), "the second dispatcher never sends without the lock")
	w.runUntilDone(t, d1, 2*time.Second)
	assert.Len(t, w.sent(t), 30)
}

// Review Focus 4.
func TestDispatcher_LostLockStopsClaiming(t *testing.T) {
	w := newWorld(t, 300)
	cfg := deliveryConfig()
	d1 := w.dispatcher(t, cfg, nil)
	w.tick(t, d1)
	require.NotEmpty(t, w.sent(t))

	var pid int32
	require.NoError(t, w.pool.QueryRow(context.Background(),
		`SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND granted
		   AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&pid))
	_, err := w.pool.Exec(context.Background(), `SELECT pg_terminate_backend($1)`, pid)
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		var n int
		require.NoError(t, w.pool.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity WHERE pid = $1`, pid).Scan(&n))
		return n == 0
	}, 5*time.Second, 10*time.Millisecond)

	// Final review, Important 3: within the liveness-check interval (no clock
	// jump) the claim itself must see that the lock is gone.
	before := len(w.sent(t))
	_, err = d1.Tick(context.Background())
	require.NoError(t, err)
	d1.Wait()
	assert.Equal(t, before, len(w.sent(t)), "a dispatcher that lost its lock claims nothing, even before its next liveness check")
	w.clk.Advance(2 * time.Second)
	w.tick(t, d1)
	assert.Equal(t, before, len(w.sent(t)), "a dispatcher that lost its lock stops claiming")

	d2 := w.dispatcher(t, cfg, nil)
	require.Eventually(t, func() bool {
		w.tick(t, d2)
		return len(w.sent(t)) > before
	}, 5*time.Second, step, "another dispatcher takes over")

	taken := len(w.sent(t))
	for range 10 {
		w.tick(t, d1)
	}
	assert.Equal(t, taken, len(w.sent(t)), "the old dispatcher does not get the lock back while it is held")
}

func TestDispatcher_LogsMasked(t *testing.T) {
	w := newWorld(t, 2)
	_, err := w.pool.Exec(context.Background(), `UPDATE deliveries SET recipient = $1 WHERE customer_id = 1`, domain.InvalidPhonePrefix+"1234567")
	require.NoError(t, err)
	w.setOverride(func(_, key, _ string) (mockprovider.Action, bool) {
		return mockprovider.Action{Status: http.StatusServiceUnavailable}, true
	})
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, 3*time.Second)
	logs := w.logs.String()
	require.NotEmpty(t, logs)
	assert.NotContains(t, logs, domain.InvalidPhonePrefix+"1234567")
	assert.NotContains(t, logs, "+905330000002")
	assert.Contains(t, logs, `"campaign_id"`)
}

// A new dispatcher that takes over the channel keeps the pause the previous one wrote.
func TestDispatcher_TakeoverHonorsActivePause(t *testing.T) {
	w := newWorld(t, 3)
	require.NoError(t, w.store.Pause429(context.Background(), domain.ChannelSMS, t0.Add(3*time.Second), 3000, t0))
	d := w.dispatcher(t, deliveryConfig(), nil)
	for w.clk.Now().Before(t0.Add(3 * time.Second)) {
		w.tick(t, d)
	}
	w.mu.Lock()
	assert.Empty(t, w.hits, "nothing is sent before the pause ends")
	w.mu.Unlock()
	w.runUntilDone(t, d, 2*time.Second)
	assert.Equal(t, map[string]int{"sent": 3}, w.statuses(t))
}

// pauseFailOnce PausedUntil'in ilk okumasinda hata verir.
type pauseFailOnce struct {
	repository.DeliveryStore
	failed bool
}

func (s *pauseFailOnce) PausedUntil(ctx context.Context, ch string) (time.Time, error) {
	if !s.failed {
		s.failed = true
		return time.Time{}, errors.New("db gecici hata")
	}
	return s.DeliveryStore.PausedUntil(ctx, ch)
}

func TestDispatcher_TakeoverPauseReadErrorKeepsPause(t *testing.T) {
	w := newWorld(t, 3)
	require.NoError(t, w.store.Pause429(context.Background(), domain.ChannelSMS, t0.Add(3*time.Second), 3000, t0))
	d := w.dispatcher(t, deliveryConfig(), &pauseFailOnce{DeliveryStore: w.store})
	_, err := d.Tick(context.Background())
	require.Error(t, err)
	for w.clk.Now().Before(t0.Add(3 * time.Second)) {
		w.tick(t, d)
	}
	w.mu.Lock()
	assert.Empty(t, w.hits, "a failed pause read must not drop the pause")
	w.mu.Unlock()
}

// Plan 17 (D76): son denemede de zaman asimi olursa istek saglayiciya ulasmis olabilir;
// satir failed degil unknown (teslimi belirsiz) olur ve tekrar denenmez.
func TestDispatcher_TimeoutOnLastAttemptIsUnknown(t *testing.T) {
	w := newWorld(t, 1)
	hang := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	t.Cleanup(hang.Close)
	w.provURL = hang.URL
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, 5*time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "unknown", r.status)
	assert.Equal(t, "timeout", r.code)
	assert.Equal(t, 3, r.attempts)
}

// Baglanti hic kurulamadiysa istek saglayiciya ulasmamistir: failed kalir.
func TestDispatcher_NetworkErrorOnLastAttemptIsFailed(t *testing.T) {
	w := newWorld(t, 1)
	closed := httptest.NewServer(http.NotFoundHandler())
	w.provURL = closed.URL
	closed.Close()
	d := w.dispatcher(t, deliveryConfig(), nil)
	w.runUntilDone(t, d, 5*time.Second)

	r := w.firstRow(t)
	assert.Equal(t, "failed", r.status)
	assert.Equal(t, "network", r.code)
}
