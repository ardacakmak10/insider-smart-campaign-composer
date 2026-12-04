package handler

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// sessionCookieName: oturum cookie'si. Path=/api: SPA dosyalarina gonderilmez.
const sessionCookieName = "scc_session"

const userKey ctxKey = 1

type userResponse struct {
	User domain.User `json:"user"`
}

func setSessionCookie(w http.ResponseWriter, value string, maxAge int, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/api",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// login: POST /api/auth/login. Token yalnizca cookie'de doner, govdede degil.
func login(a *service.AuthService, ttl time.Duration, secure bool, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !decodeJSON(w, r, &in) {
			return
		}
		u, token, err := a.Login(r.Context(), in.Email, in.Password, clientIP(r))
		if err != nil {
			writeServiceError(w, log, err)
			return
		}
		setSessionCookie(w, token, int(ttl.Seconds()), secure)
		WriteJSON(w, http.StatusOK, userResponse{User: u})
	}
}

// logout: POST /api/auth/logout (girisli). Oturum silinir, cookie temizlenir.
func logout(a *service.AuthService, secure bool, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err == nil {
			if err := a.Logout(r.Context(), c.Value); err != nil {
				writeServiceError(w, log, err)
				return
			}
		}
		setSessionCookie(w, "", -1, secure)
		w.WriteHeader(http.StatusNoContent)
	}
}

// me: GET /api/me (girisli).
func me(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	WriteJSON(w, http.StatusOK, userResponse{User: u})
}

// RequireAuth, gecerli oturumu olmayan istegi 401 ile durdurur ve kullaniciyi
// context'e koyar. Korunan uclar bu middleware'in grubuna eklenir.
func RequireAuth(a *service.AuthService, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := ""
			if c, err := r.Cookie(sessionCookieName); err == nil {
				token = c.Value
			}
			u, err := a.Authenticate(r.Context(), token)
			if err != nil {
				writeServiceError(w, log, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
		})
	}
}

// UserFrom, RequireAuth'un context'e koydugu kullaniciyi doner.
func UserFrom(ctx context.Context) (domain.User, bool) {
	u, ok := ctx.Value(userKey).(domain.User)
	return u, ok
}

// writeServiceError, service hatalarini tek yerde HTTP cevabina esler.
// Taninmayan hata 500 olur; ayrintisi istemciye gitmez, loga yazilir.
func writeServiceError(w http.ResponseWriter, log *slog.Logger, err error) {
	var verr *service.ValidationError
	var tooMany *service.TooManyAttemptsError
	switch {
	case errors.As(err, &verr):
		WriteError(w, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", verr.Fields)
	case errors.As(err, &tooMany):
		secs := int(math.Ceil(tooMany.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		WriteError(w, http.StatusTooManyRequests, "too_many_attempts", "Cok fazla deneme; biraz sonra tekrar deneyin", nil)
	case errors.Is(err, service.ErrInvalidCredentials):
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", "E-posta veya sifre hatali", nil)
	case errors.Is(err, service.ErrUnauthenticated):
		WriteError(w, http.StatusUnauthorized, "unauthenticated", "Giris yapmaniz gerekiyor", nil)
	default:
		log.Error("beklenmeyen service hatasi", "error", err)
		WriteError(w, http.StatusInternalServerError, "internal", "Beklenmeyen bir hata olustu", nil)
	}
}
