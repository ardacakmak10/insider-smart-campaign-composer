package handler_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/metrics"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// app is a router with the real services over a seeded database: the four
// demo accounts (password demo1234) and 300 customers.
type app struct {
	h     *fiber.App
	store repository.CampaignStore
	logs  *syncBuffer
	url   string
	gdb   *gorm.DB
}

func newApp(t *testing.T, client llm.Client, heartbeat time.Duration) *app {
	t.Helper()
	return newAppWith(t, client, func(d *handler.Deps) { d.SSEHeartbeat = heartbeat })
}

// newAppWith is newApp with mod applied to the router dependencies.
func newAppWith(t *testing.T, client llm.Client, mod func(*handler.Deps)) *app {
	t.Helper()
	url, gdb := dbtest.New(t)
	dbtest.Migrate(t, url)
	clk := clock.NewFake(handlerT0)
	_, err := seed.Seeder{Store: repository.NewSeedStore(gdb), Clock: clk, DemoPassword: "demo1234", Customers: 300}.
		Run(context.Background(), false)
	require.NoError(t, err)
	dbtest.AddUsers(t, gdb, "demo1234")
	cfg, err := config.Load(func(string) string { return "" })
	require.NoError(t, err)
	logs := &syncBuffer{}
	log := slog.New(slog.NewJSONHandler(logs, nil))
	store := repository.NewCampaignStore(gdb)
	camp := service.NewCampaignService(store,
		service.NewAudienceService(repository.NewAudienceStore(gdb), clk, cfg.Location),
		service.NewSegmentGenerator(client, clk), service.NewContentGenerator(client, clk), clk, log)
	deps := handler.Deps{
		Config:     service.NewConfigService(cfg),
		Readiness:  fakeReadiness{},
		Metrics:    metrics.NewRegistry(),
		Logger:     log,
		Auth:       service.NewAuthService(repository.NewUserStore(gdb), repository.NewSessionStore(gdb), clk, 8*time.Hour, service.NewLoginLimiter(100, clk)),
		SessionTTL: 8 * time.Hour,
		Campaigns:  camp,
		Stats:      service.NewStatsService(store, repository.NewStatsStore(gdb), clk, cfg.Delivery.RatePerSec),
	}
	mod(&deps)
	h := handler.NewRouter(deps)
	return &app{h: h, store: store, logs: logs, url: url, gdb: gdb}
}

// call sends a JSON request as the session in c and returns the recorder.
func (a *app) call(t *testing.T, c *http.Cookie, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, "/api"+path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c != nil {
		req.AddCookie(c)
	}
	return do(t, a.h, req)
}

type campaignJSON struct {
	ID                 int64           `json:"id"`
	Version            int             `json:"version"`
	Status             string          `json:"status"`
	Channels           []string        `json:"channels"`
	Segment            json.RawMessage `json:"segment"`
	Unmapped           []any           `json:"unmapped"`
	SegmentDescription string          `json:"segment_description"`
	Audience           *struct {
		Channels map[string]struct {
			Eligible   int            `json:"eligible"`
			ByLanguage map[string]int `json:"by_language"`
		} `json:"channels"`
		Languages []string `json:"languages"`
	} `json:"audience"`
	Contents       []contentJSON   `json:"contents"`
	ContentErrors  json.RawMessage `json:"content_errors"`
	ContentStale   bool            `json:"content_stale"`
	ABTest         bool            `json:"ab_test"`
	PlaceholderMax map[string]int  `json:"placeholder_max"`
}

type contentJSON struct {
	Language  string  `json:"language"`
	Variant   string  `json:"variant"`
	SMSBody   *string `json:"sms_body"`
	EmailBody *string `json:"email_body"`
}

// trJSON kampanya JSON'unun tr satirini doner; yoksa bos satir.
func trJSON(c campaignJSON) contentJSON {
	for _, ct := range c.Contents {
		if ct.Language == "tr" {
			return ct
		}
	}
	return contentJSON{}
}

// trContent kampanyanin tr satirini doner; yoksa bos satir.
func trContent(c domain.Campaign) domain.Content {
	if ct := c.ContentFor("tr"); ct != nil {
		return *ct
	}
	return domain.Content{}
}

func decodeCampaign(t *testing.T, rec *httptest.ResponseRecorder) campaignJSON {
	t.Helper()
	require.Less(t, rec.Code, 300, rec.Body.String())
	var out struct {
		Campaign campaignJSON `json:"campaign"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	return out.Campaign
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out), rec.Body.String())
	return out.Error.Code
}

func demoBriefText(t *testing.T, id string) string {
	t.Helper()
	for _, b := range fake.DemoBriefs() {
		if b.ID == id {
			return b.Brief
		}
	}
	t.Fatalf("no demo brief %s", id)
	return ""
}

// draftWithSegment creates a campaign of the session with brief and generates its segment.
func (a *app) draftWithSegment(t *testing.T, c *http.Cookie, brief string, channels ...string) campaignJSON {
	t.Helper()
	cj := decodeCampaign(t, a.call(t, c, http.MethodPost, "/campaigns", map[string]any{"channels": channels, "brief": brief}))
	return decodeCampaign(t, a.call(t, c, http.MethodPost, fmt.Sprintf("/campaigns/%d/segment", cj.ID), map[string]int{"version": cj.Version}))
}

type sseEvent struct {
	Event string
	Data  map[string]any
}

// parseSSE reads every event of a text/event-stream body; heartbeat comments
// (": ping") are counted, the opening comment is not.
func parseSSE(t *testing.T, r io.Reader) ([]sseEvent, int) {
	t.Helper()
	var out []sseEvent
	pings := 0
	var cur sseEvent
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == ": ping":
			pings++
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event: "):
			cur.Event = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &cur.Data), line)
		case line == "" && cur.Event != "":
			out = append(out, cur)
			cur = sseEvent{}
		}
	}
	return out, pings
}

func (a *app) streamContent(t *testing.T, c *http.Cookie, cj campaignJSON) (*httptest.ResponseRecorder, []sseEvent, int) {
	t.Helper()
	rec := a.call(t, c, http.MethodPost, fmt.Sprintf("/campaigns/%d/content", cj.ID), map[string]int{"version": cj.Version})
	evs, pings := parseSSE(t, bytes.NewReader(rec.Body.Bytes()))
	return rec, evs, pings
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{service.ErrForbidden, 403, "forbidden"},
		{service.ErrNotFound, 404, "not_found"},
		{service.ErrVersionConflict, 409, "version_conflict"},
		{service.ErrInvalidState, 409, "invalid_state"},
		{&service.SubmitBlockedError{Reasons: map[string]string{"content": "stale"}}, 422, "submit_blocked"},
		{&service.SegmentInvalidError{Errors: segment.Errors{{Path: "segment", Code: "empty", Message: "m"}}}, 422, "segment_invalid"},
		{&service.SuggestionInvalidError{}, 422, "suggestion_invalid"},
		{service.ErrMockUnsupportedBrief, 422, "mock_unsupported_brief"},
		{service.ErrLLMRefused, 422, "llm_refused"},
		{service.ErrLLMTruncated, 502, "llm_truncated"},
		{fmt.Errorf("%w: x", service.ErrLLMUnavailable), 502, "llm_unavailable"},
		{service.ErrLLMTimeout, 504, "llm_timeout"},
		{&service.RenderLimitError{Field: "sms_body", Length: 168, Limit: 160}, 422, "render_too_long"},
		{&service.AudienceEmptyError{Channel: "email"}, 422, "audience_empty"},
	}
	for _, tc := range cases {
		rec := serviceError(t, slog.New(slog.NewJSONHandler(io.Discard, nil)), tc.err)
		assert.Equal(t, tc.status, rec.Code, tc.code)
		assert.Equal(t, tc.code, errorCode(t, rec))
	}

	rec := serviceError(t, slog.New(slog.NewJSONHandler(io.Discard, nil)), &service.SubmitBlockedError{Reasons: map[string]string{"content": "stale"}})
	assert.Contains(t, rec.Body.String(), `"fields":{"content":"stale"}`)
	rec = serviceError(t, slog.New(slog.NewJSONHandler(io.Discard, nil)), &service.SegmentInvalidError{Errors: segment.Errors{{Path: "segment", Code: "empty", Message: "m"}}})
	assert.Contains(t, rec.Body.String(), `"fields":{"segment":"m"}`)
}

// TestTRJSONHasEveryErrorCode: every code the API or the SSE stream can send
// has a Turkish text (errors.<code>), and every submit-blocked reason too.
func TestTRJSONHasEveryErrorCode(t *testing.T) {
	b, err := os.ReadFile("../../web/src/i18n/tr.json")
	require.NoError(t, err)
	var tr struct {
		Errors        map[string]string            `json:"errors"`
		SubmitBlocked map[string]map[string]string `json:"submitBlocked"`
	}
	require.NoError(t, json.Unmarshal(b, &tr))
	for _, code := range []string{"forbidden", "not_found", "version_conflict", "invalid_state", "submit_blocked",
		"segment_invalid", "suggestion_invalid", "rule_invalid", "mock_unsupported_brief", "llm_refused", "llm_truncated",
		"llm_unavailable", "llm_timeout", "internal", "validation_error", "render_too_long", "audience_empty"} {
		assert.NotEmpty(t, tr.Errors[code], code)
	}
	for field, codes := range map[string][]string{
		"segment": {"missing"}, "unmapped": {"not_empty"}, "content": {"missing", "invalid", "stale"},
		"audience": {"empty"},
	} {
		for _, c := range codes {
			assert.NotEmpty(t, tr.SubmitBlocked[field][c], field+"."+c)
		}
	}
}

func TestCampaignRoutes_RequireAuth(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	for _, r := range []struct{ method, path string }{
		{"GET", "/campaigns"}, {"POST", "/campaigns"}, {"GET", "/campaigns/1"}, {"PATCH", "/campaigns/1"},
		{"POST", "/campaigns/1/segment"}, {"PUT", "/campaigns/1/segment"}, {"POST", "/campaigns/1/unmapped/0/dismiss"}, {"POST", "/campaigns/1/content"}, {"POST", "/campaigns/1/approve"},
		{"GET", "/campaigns/1/events"},
	} {
		rec := a.call(t, nil, r.method, r.path, map[string]int{"version": 1})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, r.path)
	}
}

func TestCampaignRoutes_BadIDAndBody(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	c := login(t, a.h, "ayse@demo")
	for _, p := range []string{"/campaigns/abc", "/campaigns/0", "/campaigns/-1", "/campaigns/99999999999999999999"} {
		assert.Equal(t, http.StatusNotFound, a.call(t, c, "GET", p, nil).Code, p)
	}
	assert.Equal(t, http.StatusNotFound, a.call(t, c, "GET", "/campaigns/42", nil).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, a.call(t, c, "GET", "/campaigns?status=nope", nil).Code)

	cj := decodeCampaign(t, a.call(t, c, "POST", "/campaigns", map[string]any{"channels": []string{"sms"}}))
	rec := a.call(t, c, "PATCH", fmt.Sprintf("/campaigns/%d", cj.ID), map[string]any{"name": "x"})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "version is required")
	rec = a.call(t, c, "POST", fmt.Sprintf("/campaigns/%d/segment/suggestions/x/accept", cj.ID), map[string]int{"version": 1})
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestCampaignDetail_HasPlaceholderMax(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	c := login(t, a.h, "ayse@demo")
	cj := a.draftWithSegment(t, c, demoBriefText(t, "normal"), "sms")
	got := decodeCampaign(t, a.call(t, c, "GET", fmt.Sprintf("/campaigns/%d", cj.ID), nil))
	assert.GreaterOrEqual(t, got.PlaceholderMax["first_name"], 18)
	assert.GreaterOrEqual(t, got.PlaceholderMax["city"], 10)
}

func TestContentSSE_EventsInOrder(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	c := login(t, a.h, "ayse@demo")
	cj := a.draftWithSegment(t, c, demoBriefText(t, "normal"), "sms", "email")
	rec, evs, _ := a.streamContent(t, c, cj)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotEmpty(t, evs)
	assert.Equal(t, "field", evs[0].Event)
	assert.Contains(t, []any{"tr.sms_body", "tr.email_subject", "tr.email_body"}, evs[0].Data["field"])
	last := evs[len(evs)-1]
	assert.Equal(t, "done", last.Event)
	assert.Equal(t, true, last.Data["valid"])
	assert.EqualValues(t, cj.Version+1, last.Data["version"])
}

func TestContentSSE_HeadersAndHeartbeat(t *testing.T) {
	a := newApp(t, fake.Demo(15*time.Millisecond), 2*time.Millisecond)
	c := login(t, a.h, "ayse@demo")
	cj := a.draftWithSegment(t, c, demoBriefText(t, "normal"), "sms")
	rec, evs, pings := a.streamContent(t, c, cj)
	assert.Equal(t, "text/event-stream", rec.Header().Get("Content-Type"))
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "no", rec.Header().Get("X-Accel-Buffering"), "nginx must not buffer the stream")
	assert.Positive(t, pings, "heartbeat comments keep idle proxies from closing the stream")
	assert.Equal(t, "done", evs[len(evs)-1].Event)
}

func TestContentSSE_PrepareErrorIsJSON(t *testing.T) {
	a := newApp(t, fake.Demo(0), 0)
	c := login(t, a.h, "ayse@demo")
	cj := decodeCampaign(t, a.call(t, c, "POST", "/campaigns", map[string]any{"channels": []string{"sms"}, "brief": "b"}))
	rec := a.call(t, c, "POST", fmt.Sprintf("/campaigns/%d/content", cj.ID), map[string]int{"version": cj.Version})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "validation_error", errorCode(t, rec))
}

func TestContentSSE_LLMErrorIsAnEvent(t *testing.T) {
	a := newApp(t, &segmentThenFail{Client: fake.Demo(0), err: llm.ErrTimeout}, 0)
	c := login(t, a.h, "ayse@demo")
	cj := a.draftWithSegment(t, c, demoBriefText(t, "normal"), "sms")
	rec, evs, _ := a.streamContent(t, c, cj)
	assert.Equal(t, http.StatusOK, rec.Code)
	require.NotEmpty(t, evs)
	assert.Equal(t, "error", evs[len(evs)-1].Event)
	assert.Equal(t, "llm_timeout", evs[len(evs)-1].Data["code"])
}

// segmentThenFail answers segments normally and fails every content call.
type segmentThenFail struct {
	llm.Client
	err error
}

func (s *segmentThenFail) StreamContent(context.Context, llm.ContentRequest, func(string)) (llm.Response, error) {
	return llm.Response{}, s.err
}

// blockAfterFirst streams one chunk of content and then waits for the client
// to leave: the content call cannot finish before the test cancels it.
type blockAfterFirst struct{ llm.Client }

func (b blockAfterFirst) StreamContent(ctx context.Context, _ llm.ContentRequest, on func(string)) (llm.Response, error) {
	on(`{"sms_body":"Merhaba`)
	<-ctx.Done()
	return llm.Response{}, ctx.Err()
}

func TestContentSSE_ClientDisconnect(t *testing.T) {
	a := newApp(t, blockAfterFirst{fake.Demo(0)}, time.Millisecond)
	c := login(t, a.h, "ayse@demo")
	cj := a.draftWithSegment(t, c, demoBriefText(t, "normal"), "sms")

	srv := startServer(t, a.h)
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, "POST", srv+fmt.Sprintf("/api/campaigns/%d/content", cj.ID),
		strings.NewReader(fmt.Sprintf(`{"version":%d}`, cj.Version)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(c)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	require.NoError(t, err)
	assert.NotEmpty(t, line)
	cancel()
	res.Body.Close()

	// The handler finishes on its own: attempts are saved, the campaign is unchanged.
	require.Eventually(t, func() bool {
		n, err := a.store.CountGenerations(context.Background(), cj.ID)
		return err == nil && n == 2 // segment + canceled content
	}, 5*time.Second, 10*time.Millisecond)
	got, err := a.store.Get(context.Background(), cj.ID)
	require.NoError(t, err)
	assert.Nil(t, trContent(got).SMSBody)
	assert.NotContains(t, a.logs.String(), "panic")
}

var _ = errors.New

func TestApproveHandler_RenderTooLong422(t *testing.T) {
	rec := serviceError(t, slog.New(slog.NewJSONHandler(io.Discard, nil)),
		fmt.Errorf("wrapped: %w", &service.RenderLimitError{Field: "sms_body", Length: 168, Limit: 160}))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Equal(t, "render_too_long", errorCode(t, rec))
	assert.Contains(t, rec.Body.String(), `"fields":{"sms_body":"168/160"}`)
}

func TestApproveHandler_AudienceEmpty422(t *testing.T) {
	rec := serviceError(t, slog.New(slog.NewJSONHandler(io.Discard, nil)), &service.AudienceEmptyError{Channel: "email"})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Equal(t, "audience_empty", errorCode(t, rec))
	assert.Contains(t, rec.Body.String(), `"fields":{"audience.email":"empty"}`)
}

// Plan 17: her olay turunun gecmis listesinde Turkce metni vardir; yoksa ekranda
// ham anahtar (events.types.<tip>) gorunur.
func TestTRJSONHasEveryEventType(t *testing.T) {
	b, err := os.ReadFile("../../web/src/i18n/tr.json")
	require.NoError(t, err)
	var tr struct {
		Events struct {
			Types map[string]string `json:"types"`
		} `json:"events"`
	}
	require.NoError(t, json.Unmarshal(b, &tr))
	for _, typ := range domain.EventTypes() {
		assert.NotEmpty(t, tr.Events.Types[typ], typ)
	}
}

// blockSegment blocks the segment call until its context ends.
type blockSegment struct {
	llm.Client
	started chan struct{}
}

func (b blockSegment) GenerateSegment(ctx context.Context, _ llm.SegmentRequest) (llm.Response, error) {
	close(b.started)
	<-ctx.Done()
	return llm.Response{}, ctx.Err()
}

// Fiber (fasthttp) istegin context'ini kendisi iptal etmez; kapanista suren
// LLM cagrilari durmalidir, yoksa kapanis LLM_TIMEOUT kadar bekler.
func TestShutdown_CancelsInFlightRequest(t *testing.T) {
	done := make(chan struct{})
	block := blockSegment{Client: fake.Demo(0), started: make(chan struct{})}
	a := newAppWith(t, block, func(d *handler.Deps) { d.Shutdown = done })
	c := login(t, a.h, "ayse@demo")
	cj := decodeCampaign(t, a.call(t, c, http.MethodPost, "/campaigns", map[string]any{"channels": []string{"sms"}, "brief": demoBriefText(t, "normal")}))

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		a.call(t, c, http.MethodPost, fmt.Sprintf("/campaigns/%d/segment", cj.ID), map[string]int{"version": cj.Version})
	}()
	<-block.started
	close(done)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("the request kept running after shutdown began")
	}
}

// Icerik akisi da kapanista biter (canli ozet akisi gibi).
func TestContentSSE_EndsOnShutdown(t *testing.T) {
	done := make(chan struct{})
	a := newAppWith(t, blockAfterFirst{fake.Demo(0)}, func(d *handler.Deps) { d.SSEHeartbeat, d.Shutdown = time.Hour, done })
	c := login(t, a.h, "ayse@demo")
	cj := a.draftWithSegment(t, c, demoBriefText(t, "normal"), "sms")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", startServer(t, a.h)+fmt.Sprintf("/api/campaigns/%d/content", cj.ID),
		strings.NewReader(fmt.Sprintf(`{"version":%d}`, cj.Version)))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(c)
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	r := bufio.NewReader(res.Body)
	_, err = r.ReadString('\n')
	require.NoError(t, err)

	close(done)
	start := time.Now()
	_, err = io.ReadAll(r)
	require.NoError(t, err, "the stream ends cleanly, not by the client timeout")
	assert.Less(t, time.Since(start), 2*time.Second)
}
