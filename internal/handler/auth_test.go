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
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/metrics"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

var handlerT0 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

// newAuthRouter, gercek AuthService ve Postgres ile kurulmus router doner.
// Kullanicilar: ayse@demo (editor), zeynep@demo (editor, approver); sifre demo1234.
func newAuthRouter(t *testing.T, perMin int) http.Handler {
	t.Helper()
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	h, err := auth.HashPassword("demo1234")
	require.NoError(t, err)
	for _, u := range []struct {
		email, name string
		roles       []string
	}{
		{"ayse@demo", "Ayse", []string{"editor"}},
		{"zeynep@demo", "Zeynep", []string{"editor", "approver"}},
	} {
		_, err := pool.Exec(context.Background(),
			`INSERT INTO users (email, name, password_hash, roles, created_at) VALUES ($1, $2, $3, $4, $5)`,
			u.email, u.name, h, u.roles, handlerT0)
		require.NoError(t, err)
	}
	cfg, err := config.Load(func(string) string { return "" })
	require.NoError(t, err)
	clk := clock.NewFake(handlerT0)
	return handler.NewRouter(handler.Deps{
		Config:     service.NewConfigService(cfg),
		Readiness:  fakeReadiness{},
		Metrics:    metrics.NewRegistry(),
		Logger:     slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
		Auth:       service.NewAuthService(repository.NewUserStore(pool), repository.NewSessionStore(pool), clk, 8*time.Hour, service.NewLoginLimiter(perMin, clk)),
		SessionTTL: 8 * time.Hour,
	})
}

func loginReq(body, xff string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	return req
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "scc_session" {
			return c
		}
	}
	t.Fatalf("scc_session cookie yok: %v", rec.Header().Values("Set-Cookie"))
	return nil
}

func login(t *testing.T, h http.Handler, email string) *http.Cookie {
	t.Helper()
	rec := do(t, h, loginReq(`{"email":"`+email+`","password":"demo1234"}`, ""))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return sessionCookie(t, rec)
}

func meReq(c *http.Cookie) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	if c != nil {
		req.AddCookie(c)
	}
	return req
}

func TestLogin_SetsHardenedCookie(t *testing.T) {
	h := newAuthRouter(t, 10)
	rec := do(t, h, loginReq(`{"email":"ayse@demo","password":"demo1234"}`, ""))
	require.Equal(t, http.StatusOK, rec.Code)

	c := sessionCookie(t, rec)
	assert.True(t, c.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, c.SameSite)
	assert.Equal(t, "/api", c.Path)
	assert.Equal(t, 28800, c.MaxAge)
	assert.False(t, c.Secure)
	assert.Len(t, c.Value, 43)

	assert.NotContains(t, rec.Body.String(), c.Value, "token govdede olmamali")
	var body struct {
		User struct {
			ID    int64    `json:"id"`
			Email string   `json:"email"`
			Name  string   `json:"name"`
			Roles []string `json:"roles"`
		} `json:"user"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "ayse@demo", body.User.Email)
	assert.Equal(t, []string{"editor"}, body.User.Roles)
}

func TestLogin_WrongPasswordIs401InvalidCredentials(t *testing.T) {
	h := newAuthRouter(t, 10)
	rec := do(t, h, loginReq(`{"email":"ayse@demo","password":"yanlis"}`, ""))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "invalid_credentials", decodeError(t, rec).Error.Code)
	assert.Empty(t, rec.Result().Cookies())
}

func TestLogin_MalformedJSONIs400(t *testing.T) {
	h := newAuthRouter(t, 10)
	rec := do(t, h, loginReq(`{"email":`, ""))
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "invalid_json", decodeError(t, rec).Error.Code)
}

func TestLogin_EmptyFieldsIs422(t *testing.T) {
	h := newAuthRouter(t, 10)
	rec := do(t, h, loginReq(`{"email":" ","password":""}`, ""))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	body := decodeError(t, rec)
	assert.Equal(t, "validation_error", body.Error.Code)
	assert.Equal(t, map[string]string{"email": "zorunlu", "password": "zorunlu"}, body.Error.Fields)
}

func TestLogin_TooManyAttemptsIs429WithRetryAfter(t *testing.T) {
	h := newAuthRouter(t, 2)
	for range 2 {
		rec := do(t, h, loginReq(`{"email":"ayse@demo","password":"yanlis"}`, "203.0.113.7"))
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	rec := do(t, h, loginReq(`{"email":"ayse@demo","password":"demo1234"}`, "203.0.113.7"))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "too_many_attempts", decodeError(t, rec).Error.Code)
	assert.Equal(t, "60", rec.Header().Get("Retry-After"))

	// Baska IP etkilenmez.
	rec = do(t, h, loginReq(`{"email":"ayse@demo","password":"demo1234"}`, "203.0.113.8"))
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestMe_RequiresSession(t *testing.T) {
	h := newAuthRouter(t, 10)
	rec := do(t, h, meReq(nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "unauthenticated", decodeError(t, rec).Error.Code)

	rec = do(t, h, meReq(&http.Cookie{Name: "scc_session", Value: "gecersiz"}))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "unauthenticated", decodeError(t, rec).Error.Code)
}

func TestMe_ReturnsUserWithRoles(t *testing.T) {
	h := newAuthRouter(t, 10)
	c := login(t, h, "zeynep@demo")
	rec := do(t, h, meReq(c))
	require.Equal(t, http.StatusOK, rec.Code)
	var body struct {
		User struct {
			Email string   `json:"email"`
			Roles []string `json:"roles"`
		} `json:"user"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "zeynep@demo", body.User.Email)
	assert.Equal(t, []string{"editor", "approver"}, body.User.Roles)
}

func TestLogout_ThenMeIs401(t *testing.T) {
	h := newAuthRouter(t, 10)
	c := login(t, h, "ayse@demo")

	req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.AddCookie(c)
	rec := do(t, h, req)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	cleared := sessionCookie(t, rec)
	assert.Equal(t, -1, cleared.MaxAge)
	assert.Equal(t, "/api", cleared.Path)

	assert.Equal(t, http.StatusUnauthorized, do(t, h, meReq(c)).Code)
}

func TestLogout_WithoutSessionIs401(t *testing.T) {
	h := newAuthRouter(t, 10)
	rec := do(t, h, httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestClientIP_PrefersForwardedFor(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "172.18.0.5:41234"
	assert.Equal(t, "172.18.0.5", handler.ClientIP(req))

	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	assert.Equal(t, "203.0.113.7", handler.ClientIP(req))
}

func TestWriteServiceError_UnknownErrorIs500AndLogged(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	rec := httptest.NewRecorder()
	handler.WriteServiceError(rec, log, errors.New("db baglantisi koptu"))

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	body := decodeError(t, rec)
	assert.Equal(t, "internal", body.Error.Code)
	assert.NotContains(t, rec.Body.String(), "db baglantisi koptu", "ayrinti istemciye gitmemeli")
	assert.Contains(t, logs.String(), "db baglantisi koptu")
}
