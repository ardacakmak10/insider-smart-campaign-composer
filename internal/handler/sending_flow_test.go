package handler_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/mockprovider"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/metrics"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// sender is the worker side of the app: an in-process mock provider and one
// dispatcher per channel plus the completer, on the real clock. The deliveries
// were queued at handlerT0, which is in the past, so they are due at once.
type sender struct {
	provider *mockprovider.Server
	url      string
}

func (a *app) startWorker(t *testing.T, concurrency int) *sender {
	t.Helper()
	discard := slog.New(slog.NewJSONHandler(io.Discard, nil))
	prov := mockprovider.New(mockprovider.Config{Seed: 1}, clock.System{}, discard)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = prov.Serve(ln) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = prov.Shutdown(ctx)
	})
	providerURL := "http://" + ln.Addr().String()

	cfg := config.DeliveryConfig{RatePerSec: 1000, Burst: 100, ProviderTimeout: 2 * time.Second,
		LeaseDuration: 5 * time.Second, MaxAttempts: 3, BackoffBase: 50 * time.Millisecond,
		BackoffMax: 200 * time.Millisecond, RetryAfterCap: time.Second, MaxRateLimitedWait: 5 * time.Second,
		Concurrency: concurrency}
	clk := clock.System{}
	store := repository.NewDeliveryStore(a.gdb)
	m := delivery.NewMetrics(metrics.NewRegistry(), store, clk)
	p := delivery.NewHTTPProvider(providerURL, cfg.ProviderTimeout, clk)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for _, ch := range domain.Channels() {
		d := delivery.NewDispatcher(delivery.DispatcherConfig{Channel: ch, DatabaseURL: a.url, Delivery: cfg,
			LockRetry: 50 * time.Millisecond, IdlePoll: 20 * time.Millisecond},
			store, p, delivery.NewLimiter(cfg.RatePerSec, cfg.Burst, clk.Now()), clk, m, discard, func() float64 { return 0.5 })
		wg.Add(1)
		go func() { defer wg.Done(); d.Run(ctx) }()
	}
	wg.Add(1)
	go func() { defer wg.Done(); delivery.RunCompleter(ctx, store, clk, 50*time.Millisecond, discard) }()
	// Before the database is dropped (dbtest cleanup runs after this one).
	t.Cleanup(func() { cancel(); wg.Wait() })
	return &sender{provider: prov, url: providerURL}
}

func (s *sender) sent(t *testing.T) []mockprovider.Message {
	t.Helper()
	res, err := http.Get(s.url + "/sent")
	require.NoError(t, err)
	defer res.Body.Close()
	var out struct {
		Messages []mockprovider.Message `json:"messages"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
	return out.Messages
}

func (a *app) statusOf(t *testing.T, c *http.Cookie, id int64) string {
	t.Helper()
	return decodeCampaign(t, a.call(t, c, http.MethodGet, path(id, ""), nil)).Status
}

func (a *app) deliveryCounts(t *testing.T, id int64) map[string]int {
	t.Helper()
	rows, err := a.gdb.Raw(
		`SELECT status, count(*) FROM deliveries WHERE campaign_id = $1 GROUP BY status`, id).Rows()
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		require.NoError(t, rows.Scan(&s, &n))
		out[s] = n
	}
	require.NoError(t, rows.Err())
	return out
}

type eventJSON struct {
	Type    string          `json:"type"`
	ActorID json.RawMessage `json:"actor_id"`
	Payload json.RawMessage `json:"payload"`
}

func (a *app) eventList(t *testing.T, c *http.Cookie, id int64) []eventJSON {
	t.Helper()
	rec := a.call(t, c, http.MethodGet, path(id, "/events"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var out struct {
		Events []eventJSON `json:"events"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	return out.Events
}

// Section 15: login -> segment -> content -> submit -> approve -> start -> completed.
func TestSendingFlow_EndToEnd(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.ready(t, ayse, "normal", "sms", "email")
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/submit"), ver(cj)))
	cj = decodeCampaign(t, a.call(t, ayse, http.MethodPost, path(cj.ID, "/approve"), ver(cj)))
	queued := a.deliveryCounts(t, cj.ID)[domain.DeliveryPending]
	require.Positive(t, queued)
	// The seed has about 1% invalid recipients, often none in one segment; two
	// queued rows per channel are made invalid so the http_400 path always runs.
	err := a.gdb.Exec(`
		UPDATE deliveries d SET recipient = CASE d.channel
		         WHEN 'sms' THEN @prefix || lpad(x.rn::text, 7, '0')
		         ELSE 'gecersiz' || x.rn || '@' || @domain END
		  FROM (SELECT id, row_number() OVER (PARTITION BY channel ORDER BY customer_id) AS rn
		          FROM deliveries WHERE campaign_id = @campaign) x
		 WHERE d.id = x.id AND x.rn <= 2`,
		map[string]any{"campaign": cj.ID, "prefix": domain.InvalidPhonePrefix, "domain": domain.InvalidEmailDomain}).Error
	require.NoError(t, err)

	w := a.startWorker(t, 16)
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/start"), nil).Code)
	require.Eventually(t, func() bool { return a.statusOf(t, ayse, cj.ID) == "completed" },
		15*time.Second, 50*time.Millisecond, "the campaign completes")

	counts := a.deliveryCounts(t, cj.ID)
	assert.Zero(t, counts[domain.DeliveryPending]+counts[domain.DeliveryInFlight])
	msgs := w.sent(t)
	seen := map[string]int{}
	for _, m := range msgs {
		seen[m.Channel+" "+m.To]++
	}
	for k, n := range seen {
		assert.Equal(t, 1, n, "every recipient gets exactly one message: %s", k)
	}
	assert.Len(t, msgs, counts[domain.DeliverySent], "provider messages = sent rows")

	var invalid, invalidFailed int
	require.NoError(t, a.gdb.Raw(`
		SELECT count(*), count(*) FILTER (WHERE status = 'failed' AND last_error_code = 'http_400')
		  FROM deliveries WHERE campaign_id = @campaign
		   AND (recipient LIKE @prefix || '%' OR recipient LIKE '%@' || @domain)`,
		map[string]any{"campaign": cj.ID, "prefix": domain.InvalidPhonePrefix, "domain": domain.InvalidEmailDomain}).Row().Scan(&invalid, &invalidFailed))
	assert.GreaterOrEqual(t, invalid, 4)
	assert.Equal(t, invalid, invalidFailed, "invalid recipients fail with http_400")
	assert.Equal(t, queued, counts[domain.DeliverySent]+counts[domain.DeliveryFailed]+counts[domain.DeliverySkippedNoConsent])

	evs := a.eventList(t, ayse, cj.ID)
	require.GreaterOrEqual(t, len(evs), 3)
	last := evs[len(evs)-3:]
	assert.Equal(t, []string{"approved", "started", "completed"}, []string{last[0].Type, last[1].Type, last[2].Type})
	var approved struct {
		Deliveries map[string]int `json:"deliveries"`
	}
	require.NoError(t, json.Unmarshal(last[0].Payload, &approved))
	assert.Equal(t, queued, approved.Deliveries["sms"]+approved.Deliveries["email"])
	assert.Positive(t, approved.Deliveries["sms"])
	assert.Positive(t, approved.Deliveries["email"])
	assert.Equal(t, "null", string(last[2].ActorID), "the system completes the campaign")
}

func TestSendingFlow_StopMidway(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.approvedVia(t, ayse)

	w := a.startWorker(t, 4)
	// A slow provider: the override runs under the provider's lock, so requests
	// are accepted one by one.
	w.provider.SetOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		time.Sleep(20 * time.Millisecond)
		return mockprovider.Action{}, false
	})
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/start"), nil).Code)
	require.Eventually(t, func() bool { return len(w.sent(t)) >= 5 }, 10*time.Second, 10*time.Millisecond)

	rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/stop"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	atStop := a.deliveryCounts(t, cj.ID)
	assert.Zero(t, atStop[domain.DeliveryPending], "stop cancels every pending row")
	assert.Positive(t, atStop[domain.DeliveryCancelled])
	limit := atStop[domain.DeliverySent] + atStop[domain.DeliveryInFlight]

	time.Sleep(time.Second)
	n := len(w.sent(t))
	assert.LessOrEqual(t, n, limit, "only the rows in flight at stop may still arrive")
	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, n, len(w.sent(t)), "nothing new is sent after stop")
	assert.Equal(t, "stopped", a.statusOf(t, ayse, cj.ID), "a stopped campaign never completes")
}

// The owner approves and starts their own campaign (D64, D79).
func TestSendingFlow_OwnerStartsOwn(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	zeynep := login(t, a.h, "zeynep@demo")
	cj := a.approvedVia(t, zeynep)

	rec := a.call(t, zeynep, http.MethodPost, path(cj.ID, "/start"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "sending", decodeCampaign(t, rec).Status)
}

// D65: pause holds the queue; resume sends the rest once, with the same rows.
func TestSendingFlow_PauseThenResume(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.approvedVia(t, ayse)

	w := a.startWorker(t, 4)
	w.provider.SetOverride(func(_, _, _ string) (mockprovider.Action, bool) {
		time.Sleep(20 * time.Millisecond)
		return mockprovider.Action{}, false
	})
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/start"), nil).Code)
	require.Eventually(t, func() bool { return len(w.sent(t)) >= 5 }, 10*time.Second, 10*time.Millisecond)

	rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/pause"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	atPause := a.deliveryCounts(t, cj.ID)
	assert.Positive(t, atPause[domain.DeliveryPending], "pause keeps the queue")
	assert.Zero(t, atPause[domain.DeliveryCancelled])
	limit := atPause[domain.DeliverySent] + atPause[domain.DeliveryInFlight]
	time.Sleep(time.Second)
	n := len(w.sent(t))
	assert.LessOrEqual(t, n, limit, "only the rows in flight at pause may still arrive")
	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, n, len(w.sent(t)), "nothing new is sent while paused")
	assert.Equal(t, "paused", a.statusOf(t, ayse, cj.ID), "a paused campaign never completes")

	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/resume"), nil).Code)
	require.Eventually(t, func() bool { return a.statusOf(t, ayse, cj.ID) == "completed" }, 20*time.Second, 50*time.Millisecond)

	counts := a.deliveryCounts(t, cj.ID)
	assert.Zero(t, counts[domain.DeliveryCancelled])
	keys := map[string]bool{}
	for _, m := range w.sent(t) {
		assert.False(t, keys[m.IdempotencyKey], "each row reaches the provider once")
		keys[m.IdempotencyKey] = true
	}
	assert.Equal(t, counts[domain.DeliverySent], len(keys))
	types := map[string]bool{}
	for _, e := range a.eventList(t, ayse, cj.ID) {
		types[e.Type] = true
	}
	assert.True(t, types["paused"] && types["resumed"] && types["completed"], types)
}

func TestSendingFlow_PauseThenCancel(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.approvedVia(t, ayse)
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/start"), nil).Code)
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/pause"), nil).Code)
	rec := a.call(t, ayse, http.MethodPost, path(cj.ID, "/stop"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "stopped", decodeCampaign(t, rec).Status)
	assert.Zero(t, a.deliveryCounts(t, cj.ID)[domain.DeliveryPending])
}
