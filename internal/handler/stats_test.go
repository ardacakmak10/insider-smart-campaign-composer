package handler_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
)

type statsJSON struct {
	CampaignID int64  `json:"campaign_id"`
	Status     string `json:"status"`
	Total      int    `json:"total"`
	Sent       int    `json:"sent"`
	Queued     int    `json:"queued"`
	Channels   []struct {
		Channel   string `json:"channel"`
		PerSecond []int  `json:"per_second"`
	} `json:"channels"`
	RecentErrors []any `json:"recent_errors"`
}

func TestStatsHandler_OKAnd404(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	ayse, mehmet, can := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo"), login(t, a.h, "can@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	require.Equal(t, http.StatusOK, a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), nil).Code)

	rec := a.call(t, can, http.MethodGet, path(cj.ID, "/stats"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var st statsJSON
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &st))
	assert.Equal(t, cj.ID, st.CampaignID)
	assert.Equal(t, "sending", st.Status)
	assert.Positive(t, st.Total)
	assert.Equal(t, st.Total, st.Queued)
	require.Len(t, st.Channels, len(cj.Channels))
	assert.Len(t, st.Channels[0].PerSecond, 60)
	assert.NotNil(t, st.RecentErrors, "an empty list, not null")

	assertError(t, a.call(t, can, http.MethodGet, path(999999, "/stats"), nil), http.StatusNotFound, "not_found")
	assertError(t, a.call(t, nil, http.MethodGet, path(cj.ID, "/stats"), nil), http.StatusUnauthorized, "unauthenticated")
}

func streamApp(t *testing.T, every, heartbeat time.Duration) *app {
	t.Helper()
	return newAppWith(t, fake.Demo(0), func(d *handler.Deps) {
		d.StatsInterval, d.SSEHeartbeat = every, heartbeat
	})
}

// openStream connects to the stats stream of id through a real server.
func openStream(t *testing.T, ctx context.Context, srv *httptest.Server, c *http.Cookie, id int64) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api"+path(id, "/stats/stream"), nil)
	require.NoError(t, err)
	req.AddCookie(c)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { res.Body.Close() })
	return res
}

// nextEvent reads lines until one whole event; comments are skipped.
func nextEvent(t *testing.T, r *bufio.Reader) sseEvent {
	t.Helper()
	var cur sseEvent
	for {
		line, err := r.ReadString('\n')
		require.NoError(t, err)
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "event: "):
			cur.Event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &cur.Data))
		case line == "" && cur.Event != "":
			return cur
		}
	}
}

func (a *app) startedVia(t *testing.T) (campaignJSON, *http.Cookie) {
	t.Helper()
	ayse, mehmet := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	require.Equal(t, http.StatusOK, a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), nil).Code)
	return cj, ayse
}

func TestStatsStream_FirstEventIsFullSummary(t *testing.T) {
	a := streamApp(t, time.Hour, time.Hour)
	cj, ayse := a.startedVia(t)
	srv := httptest.NewServer(a.h)
	// Cleanup, not defer: the stream body closes first, so Close does not wait on it.
	t.Cleanup(srv.Close)

	res := openStream(t, context.Background(), srv, ayse, cj.ID)
	require.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "text/event-stream", res.Header.Get("Content-Type"))
	ev := nextEvent(t, bufio.NewReader(res.Body))
	assert.Equal(t, "stats", ev.Event)
	assert.Equal(t, float64(cj.ID), ev.Data["campaign_id"])
	assert.Equal(t, "sending", ev.Data["status"])
	assert.Contains(t, ev.Data, "channels")
	assert.Contains(t, ev.Data, "recent_errors")
}

func TestStatsStream_UpdatesWhileSending(t *testing.T) {
	a := streamApp(t, 20*time.Millisecond, time.Hour)
	cj, ayse := a.startedVia(t)
	srv := httptest.NewServer(a.h)
	// Cleanup, not defer: the stream body closes first, so Close does not wait on it.
	t.Cleanup(srv.Close)

	r := bufio.NewReader(openStream(t, context.Background(), srv, ayse, cj.ID).Body)
	assert.Equal(t, float64(0), nextEvent(t, r).Data["sent"])
	_, err := a.pool.Exec(context.Background(), `UPDATE deliveries SET status = 'sent', sent_at = $2 WHERE id = (
		SELECT id FROM deliveries WHERE campaign_id = $1 ORDER BY id LIMIT 1)`, cj.ID, handlerT0)
	require.NoError(t, err)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if nextEvent(t, r).Data["sent"] == float64(1) {
			return
		}
	}
	t.Fatal("no event with the new sent count")
}

// Review Focus 3.
func TestStatsStream_TerminalSendsOnceThenHeartbeat(t *testing.T) {
	a := streamApp(t, 20*time.Millisecond, 30*time.Millisecond)
	cj, ayse := a.startedVia(t)
	_, err := a.pool.Exec(context.Background(), `UPDATE campaigns SET status = 'completed' WHERE id = $1`, cj.ID)
	require.NoError(t, err)
	srv := httptest.NewServer(a.h)
	// Cleanup, not defer: the stream body closes first, so Close does not wait on it.
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	res := openStream(t, ctx, srv, ayse, cj.ID)
	evs, pings := parseSSE(t, res.Body)
	require.Len(t, evs, 1)
	assert.Equal(t, "completed", evs[0].Data["status"])
	assert.GreaterOrEqual(t, pings, 1)
}

// Review Focus 2.
func TestStatsStream_ClientDisconnectStops(t *testing.T) {
	a := streamApp(t, 10*time.Millisecond, 10*time.Millisecond)
	cj, ayse := a.startedVia(t)
	done := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.h.ServeHTTP(w, r)
		if strings.HasSuffix(r.URL.Path, "/stream") {
			done <- struct{}{}
		}
	}))
	// Cleanup, not defer: the stream body closes first, so Close does not wait on it.
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(context.Background())
	res := openStream(t, ctx, srv, ayse, cj.ID)
	nextEvent(t, bufio.NewReader(res.Body))
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the stream handler did not return after the client left")
	}
}

func TestStatsStream_NotFoundIsJSON(t *testing.T) {
	a := streamApp(t, time.Hour, time.Hour)
	can := login(t, a.h, "can@demo")
	assertError(t, a.call(t, can, http.MethodGet, path(999999, "/stats/stream"), nil), http.StatusNotFound, "not_found")
}

// Review Focus 5: a scheduled campaign's stream keeps asking, so the page sees it start.
func TestStatsStream_ScheduledKeepsPolling(t *testing.T) {
	a := streamApp(t, 20*time.Millisecond, time.Hour)
	ayse, mehmet := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	rec := a.call(t, mehmet, http.MethodPost, path(cj.ID, "/start"), map[string]any{"scheduled_at": handlerT0.Add(time.Hour).Format(time.RFC3339)})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	srv := httptest.NewServer(a.h)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	evs, _ := parseSSE(t, openStream(t, ctx, srv, ayse, cj.ID).Body)
	require.GreaterOrEqual(t, len(evs), 2)
	assert.Equal(t, "scheduled", evs[0].Data["status"])
}

// Review Focus 4: a paused campaign is not settled; the live panel keeps polling.
func TestStatsStream_PausedKeepsPolling(t *testing.T) {
	a := streamApp(t, 20*time.Millisecond, time.Hour)
	ayse := login(t, a.h, "ayse@demo")
	cj := a.approvedVia(t, ayse, ayse)
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/start"), nil).Code)
	require.Equal(t, http.StatusOK, a.call(t, ayse, http.MethodPost, path(cj.ID, "/pause"), nil).Code)
	srv := httptest.NewServer(a.h)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	evs, _ := parseSSE(t, openStream(t, ctx, srv, ayse, cj.ID).Body)
	require.GreaterOrEqual(t, len(evs), 2)
	assert.Equal(t, "paused", evs[0].Data["status"])
}

// Kapanista acik akislar beklenmez: Shutdown kapandiginda akis hemen biter.
func TestStatsStream_EndsOnShutdown(t *testing.T) {
	done := make(chan struct{})
	a := newAppWith(t, fake.Demo(0), func(d *handler.Deps) {
		d.StatsInterval, d.SSEHeartbeat, d.Shutdown = time.Hour, time.Hour, done
	})
	ayse, mehmet := login(t, a.h, "ayse@demo"), login(t, a.h, "mehmet@demo")
	cj := a.approvedVia(t, ayse, mehmet)
	srv := httptest.NewServer(a.h)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res := openStream(t, ctx, srv, ayse, cj.ID)
	r := bufio.NewReader(res.Body)
	nextEvent(t, r)
	close(done)
	start := time.Now()
	_, err := io.ReadAll(r)
	require.NoError(t, err, "the stream ends cleanly, not by the client timeout")
	assert.Less(t, time.Since(start), 2*time.Second)
}
