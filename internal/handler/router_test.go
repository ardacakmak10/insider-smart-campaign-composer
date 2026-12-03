package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/metrics"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// fakeReadiness, /readyz testleri icin istenen sonucu donen sahte kontroldur.
type fakeReadiness struct{ err error }

func (f fakeReadiness) Ready(context.Context) error { return f.err }

type errorBody struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
	} `json:"error"`
}

func newRouter(t *testing.T, ready service.ReadinessChecker) (http.Handler, *bytes.Buffer) {
	t.Helper()
	cfg, err := config.Load(func(string) string { return "" })
	require.NoError(t, err)
	var logs bytes.Buffer
	return handler.NewRouter(handler.Deps{
		Config:    service.NewConfigService(cfg),
		Readiness: ready,
		Metrics:   metrics.NewRegistry(),
		Logger:    slog.New(slog.NewJSONHandler(&logs, nil)),
	}), &logs
}

func do(t *testing.T, h http.Handler, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	var body errorBody
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "govde hata formatinda olmali: %s", rec.Body.String())
	return body
}

func TestConfigEndpoint_ReturnsLLMMode(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/api/config", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"llm_mode":"mock"}`, rec.Body.String())
}

func TestReadyz_ReturnsServiceUnavailableWhenCheckFails(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{err: errors.New("migration geride")})
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Equal(t, "not_ready", decodeError(t, rec).Error.Code)
}

func TestReadyz_OKWhenReady(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHealthz_AlwaysOK(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{err: errors.New("db yok")})
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	assert.Equal(t, http.StatusOK, rec.Code, "surec ayaktaysa healthz DB'ye bakmadan 200 donmeli")
}

func TestRequireJSON_RejectsFormPost(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	req := httptest.NewRequest(http.MethodPost, "/api/anything", strings.NewReader("a=b"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := do(t, h, req)

	assert.Equal(t, http.StatusUnsupportedMediaType, rec.Code)
	assert.Equal(t, "unsupported_media_type", decodeError(t, rec).Error.Code)
}

func TestRequireJSON_AcceptsJSONWithCharset(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true })
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	rec := httptest.NewRecorder()

	handler.RequireJSON(next).ServeHTTP(rec, req)
	assert.True(t, called)
}

func TestRequireJSON_AllowsBodylessPost(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true })
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	rec := httptest.NewRecorder()

	handler.RequireJSON(next).ServeHTTP(rec, req)
	assert.True(t, called, "govdesiz POST (orn. /logout) engellenmemeli")
}

func TestUnknownAPIRoute_ReturnsJSON404(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/api/yok", nil))

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "not_found", decodeError(t, rec).Error.Code)
}

func TestWrongMethod_ReturnsJSON405(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	rec := do(t, h, httptest.NewRequest(http.MethodDelete, "/api/config", nil))

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Equal(t, "method_not_allowed", decodeError(t, rec).Error.Code)
}

func TestMetrics_Exposed(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "go_goroutines")
}

func TestRequestID_IsSetOnResponse(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})

	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	assert.NotEmpty(t, rec.Header().Get("X-Request-ID"), "istemci vermediyse uretilmeli")

	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("X-Request-ID", "abc-123")
	rec = do(t, h, req)
	assert.Equal(t, "abc-123", rec.Header().Get("X-Request-ID"), "istemcinin verdigi korunmali")
}

func TestRecover_ReturnsJSON500AndLogs(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	panics := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("beklenmedik") })
	rec := httptest.NewRecorder()

	handler.Recover(log)(panics).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	body := decodeError(t, rec)
	assert.Equal(t, "internal", body.Error.Code)
	assert.NotContains(t, body.Error.Message, "beklenmedik", "panik ayrintisi istemciye sizmamali")
	assert.Contains(t, logs.String(), "beklenmedik", "panik loglanmali")
}
