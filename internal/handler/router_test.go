package handler_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gofiber/fiber/v3"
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

func newRouter(t *testing.T, ready service.ReadinessChecker) (*fiber.App, *bytes.Buffer) {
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

// middlewareApp tek bir middleware'i ve arkasindaki handler'i tasiyan,
// router'in hata yakalayicisini kullanmayan en kucuk uygulamadir.
func middlewareApp(mw fiber.Handler, method string, h fiber.Handler) *fiber.App {
	app := fiber.New()
	app.Use(mw)
	app.Add([]string{method}, "/x", h)
	return app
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
	var body struct {
		LLMMode string `json:"llm_mode"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "mock", body.LLMMode)
}

func TestConfigEndpoint_ListsDemoAccountsWithoutPasswords(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var body struct {
		DemoAccounts []struct {
			Email   string `json:"email"`
			Name    string `json:"name"`
			Purpose string `json:"purpose"`
		} `json:"demo_accounts"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.DemoAccounts, 1)
	for _, a := range body.DemoAccounts {
		assert.NotEmpty(t, a.Purpose, a.Email)
	}
	assert.NotContains(t, rec.Body.String(), "demo1234")
	assert.NotContains(t, rec.Body.String(), `"password":`, "hesaplarda sifre alani olmamali")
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
	var called atomic.Bool
	app := middlewareApp(handler.RequireJSON, http.MethodPost, func(c fiber.Ctx) error { called.Store(true); return nil })
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	do(t, app, req)
	assert.True(t, called.Load())
}

func TestRequireJSON_AllowsBodylessPost(t *testing.T) {
	var called atomic.Bool
	app := middlewareApp(handler.RequireJSON, http.MethodPost, func(c fiber.Ctx) error { called.Store(true); return nil })

	do(t, app, httptest.NewRequest(http.MethodPost, "/x", nil))
	assert.True(t, called.Load(), "govdesiz POST (orn. /logout) engellenmemeli")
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
	app := middlewareApp(handler.Recover(log), http.MethodGet, func(fiber.Ctx) error { panic("beklenmedik") })

	rec := do(t, app, httptest.NewRequest(http.MethodGet, "/x", nil))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	body := decodeError(t, rec)
	assert.Equal(t, "internal", body.Error.Code)
	assert.NotContains(t, body.Error.Message, "beklenmedik", "panik ayrintisi istemciye sizmamali")
	assert.Contains(t, logs.String(), "beklenmedik", "panik loglanmali")
}

func TestPanicInAPI_IsAccessLoggedAs500(t *testing.T) {
	var logs bytes.Buffer
	// Config service verilmedi: /api/config handler'i nil pointer ile panik yapar.
	h := handler.NewRouter(handler.Deps{
		Readiness: fakeReadiness{},
		Metrics:   metrics.NewRegistry(),
		Logger:    slog.New(slog.NewJSONHandler(&logs, nil)),
	})

	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/api/config", nil))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	var accessLine map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m))
		if m["msg"] == "http" {
			accessLine = m
		}
	}
	require.NotNil(t, accessLine, "panik olan istek de access loga dusmeli: %s", logs.String())
	assert.EqualValues(t, http.StatusInternalServerError, accessLine["status"])
}

func TestRequestID_RejectsUnsafeClientValue(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	req.Header.Set("X-Request-ID", "bad id<script>")

	got := do(t, h, req).Header().Get("X-Request-ID")
	assert.NotEqual(t, "bad id<script>", got, "guvenli olmayan karakterler kabul edilmemeli")
	assert.Regexp(t, `^[0-9a-f]{16}$`, got, "yerine yeni kimlik uretilmeli")
}

// Akan bir cevapta (SSE) panik olursa akisa JSON hata govdesi eklenmez,
// panik loglanir ve surec dusmez: akis Fiber'in yazicisinda, handler'dan sonra
// calistigi icin Recover middleware'i onu yakalayamaz; streamSSE yakalar.
func TestStreamSSE_PanicIsLoggedAndStreamCloses(t *testing.T) {
	var logs syncBuffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	app := middlewareApp(handler.Recover(log), http.MethodGet, func(c fiber.Ctx) error {
		return handler.StreamSSE(c, log, func(send func(string, any) error) {
			_ = send("x", 1)
			panic("akis ortasinda")
		})
	})

	rec := do(t, app, httptest.NewRequest(http.MethodGet, "/x", nil))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, ": open\n\nevent: x\ndata: 1\n\n", rec.Body.String(), "akisa hata govdesi eklenmemeli")
	assert.Contains(t, logs.String(), "akis ortasinda")
	assert.Contains(t, logs.String(), `"stack"`)
}

func TestRecover_LogsStackTrace(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	app := middlewareApp(handler.Recover(log), http.MethodGet, func(fiber.Ctx) error { panic("beklenmedik") })

	do(t, app, httptest.NewRequest(http.MethodGet, "/x", nil))

	assert.Contains(t, logs.String(), `"stack"`)
	assert.Contains(t, logs.String(), "goroutine")
}

func TestRequireJSON_RejectsTextPlainPost(t *testing.T) {
	// HTML formu enctype="text/plain" ile de gonderebilir; bu da reddedilmeli.
	h, _ := newRouter(t, fakeReadiness{})
	req := httptest.NewRequest(http.MethodPost, "/api/anything", strings.NewReader(`{"a":1}`))
	req.Header.Set("Content-Type", "text/plain")

	assert.Equal(t, http.StatusUnsupportedMediaType, do(t, h, req).Code)
}

func TestRequireJSON_RejectsChunkedFormPost(t *testing.T) {
	// Uzunlugu bilinmeyen (chunked) govde de govde sayilmali.
	h, _ := newRouter(t, fakeReadiness{})
	req := httptest.NewRequest(http.MethodPost, "/api/anything", strings.NewReader("a=b"))
	req.ContentLength = -1
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	assert.Equal(t, http.StatusUnsupportedMediaType, do(t, h, req).Code)
}

// The worker serves only the ops endpoints; /api does not exist there.
func TestOpsRouter_HealthReadyMetrics(t *testing.T) {
	reg := metrics.NewRegistry()
	log := slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))
	h := handler.NewOpsRouter(fakeReadiness{}, reg, log)
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		assert.Equal(t, http.StatusOK, do(t, h, httptest.NewRequest(http.MethodGet, path, nil)).Code, path)
	}
	down := handler.NewOpsRouter(fakeReadiness{err: errors.New("db yok")}, reg, log)
	assert.Equal(t, http.StatusServiceUnavailable, do(t, down, httptest.NewRequest(http.MethodGet, "/readyz", nil)).Code)
	rec := do(t, h, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "not_found", decodeError(t, rec).Error.Code)
}

// Govde siniri (1 MB) Fiber'de tutulur; asan istek tek hata formatinda 413'tur.
// Sunucu Content-Length'e bakip govdeyi okumadan cevap verir ve baglantiyi
// kapatir; govde gonderilmeden cevap okunur.
func TestBodyTooLarge_Is413(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	conn, err := net.Dial("tcp", strings.TrimPrefix(startServer(t, h), "http://"))
	require.NoError(t, err)
	defer conn.Close()
	_, err = fmt.Fprintf(conn, "POST /api/auth/login HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n", 2<<20)
	require.NoError(t, err)
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	defer res.Body.Close()
	var body errorBody
	require.NoError(t, json.NewDecoder(res.Body).Decode(&body))

	assert.Equal(t, http.StatusRequestEntityTooLarge, res.StatusCode)
	assert.Equal(t, "payload_too_large", body.Error.Code)
}

// Sunucu zaman asimlari: yavas istek gonderen istemci baglanti tutamaz.
func TestRouter_HasReadAndIdleTimeouts(t *testing.T) {
	h, _ := newRouter(t, fakeReadiness{})
	assert.Positive(t, h.Config().ReadTimeout)
	assert.Positive(t, h.Config().IdleTimeout)
	assert.Zero(t, h.Config().WriteTimeout, "SSE akislari uzun surer")
}
