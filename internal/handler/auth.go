package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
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
	var blocked *service.SubmitBlockedError
	var segInvalid *service.SegmentInvalidError
	var sugInvalid *service.SuggestionInvalidError
	var ruleInvalid *service.RuleInvalidError
	var renderLimit *service.RenderLimitError
	var audEmpty *service.AudienceEmptyError
	switch {
	case errors.Is(err, context.Canceled):
		// Istemci gitti; yazilacak kimse yok.
		log.Info("istek istemci tarafindan iptal edildi")
	case errors.Is(err, service.ErrForbidden):
		WriteError(w, http.StatusForbidden, "forbidden", "Bu islem icin yetkiniz yok", nil)
	case errors.Is(err, service.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "Boyle bir kayit yok", nil)
	case errors.Is(err, service.ErrVersionConflict):
		WriteError(w, http.StatusConflict, "version_conflict", "Kampanya baska bir yerde degisti; sayfayi yenileyin", nil)
	case errors.Is(err, service.ErrInvalidState):
		WriteError(w, http.StatusConflict, "invalid_state", "Kampanyanin durumu bu isleme uygun degil", nil)
	case errors.As(err, &blocked):
		WriteError(w, http.StatusUnprocessableEntity, "submit_blocked", "Kampanya onaya gonderilemez", blocked.Reasons)
	case errors.As(err, &segInvalid):
		WriteError(w, http.StatusUnprocessableEntity, "segment_invalid", "Brief'ten gecerli bir segment cikarilamadi", segmentFields(segInvalid.Errors))
	case errors.As(err, &ruleInvalid):
		WriteError(w, http.StatusUnprocessableEntity, "rule_invalid", "Kural gecersiz", segmentFields(ruleInvalid.Errors))
	case errors.As(err, &sugInvalid):
		WriteError(w, http.StatusUnprocessableEntity, "suggestion_invalid", "Oneri segmente eklenemez", segmentFields(sugInvalid.Errors))
	case errors.As(err, &renderLimit):
		WriteError(w, http.StatusUnprocessableEntity, "render_too_long", "Bir alicinin mesaji karakter sinirini asiyor",
			map[string]string{renderLimit.Field: fmt.Sprintf("%d/%d", renderLimit.Length, renderLimit.Limit)})
	case errors.As(err, &audEmpty):
		WriteError(w, http.StatusUnprocessableEntity, "audience_empty", "Secili bir kanalda izinli alici kalmadi",
			map[string]string{"audience." + audEmpty.Channel: "empty"})
	case errors.Is(err, service.ErrMockUnsupportedBrief):
		WriteError(w, http.StatusUnprocessableEntity, "mock_unsupported_brief", "Mock modu brief'te katalogdaki kriterlerden hicbirini bulamadi", nil)
	case errors.Is(err, service.ErrLLMRefused):
		WriteError(w, http.StatusUnprocessableEntity, "llm_refused", "Model bu istegi yanitlamadi", nil)
	case errors.Is(err, service.ErrLLMTruncated):
		WriteError(w, http.StatusBadGateway, "llm_truncated", "Model cevabi tamamlayamadi", nil)
	case errors.Is(err, service.ErrLLMUnavailable):
		log.Warn("llm ulasilamadi", "error", err)
		WriteError(w, http.StatusBadGateway, "llm_unavailable", "Modele su an ulasilamiyor", nil)
	case errors.Is(err, service.ErrLLMTimeout):
		WriteError(w, http.StatusGatewayTimeout, "llm_timeout", "Model zamaninda cevap vermedi", nil)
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

// segmentFields segment hatalarini path -> mesaj olarak verir.
func segmentFields(errs segment.Errors) map[string]string {
	out := map[string]string{}
	for _, e := range errs {
		k := e.Path
		if k == "" {
			k = "segment"
		}
		if _, ok := out[k]; !ok {
			out[k] = e.Message
		}
	}
	return out
}
