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

	"github.com/gofiber/fiber/v3"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// sessionCookieName: oturum cookie'si. Path=/api: SPA dosyalarina gonderilmez.
const sessionCookieName = "scc_session"

const userKey ctxKey = 1

// cookieExpired cookie'yi silmek icin gecmis bir tarihtir: Fiber negatif
// MaxAge yazmaz, silme Expires ile yapilir.
var cookieExpired = time.Unix(0, 0).UTC()

type userResponse struct {
	User domain.User `json:"user"`
}

// setSessionCookie oturum cookie'sini yazar; maxAge <= 0 cookie'yi siler.
func setSessionCookie(c fiber.Ctx, value string, maxAge int, secure bool) {
	ck := &fiber.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/api",
		MaxAge:   maxAge,
		HTTPOnly: true,
		Secure:   secure,
		SameSite: fiber.CookieSameSiteStrictMode,
	}
	if maxAge <= 0 {
		ck.MaxAge, ck.Expires = 0, cookieExpired
	}
	c.Cookie(ck)
}

// login: POST /api/auth/login. Token yalnizca cookie'de doner, govdede degil.
func login(a *service.AuthService, ttl time.Duration, secure bool, log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		var in struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if !decodeJSON(c, &in) {
			return nil
		}
		u, token, err := a.Login(c.Context(), in.Email, in.Password, clientIP(c))
		if err != nil {
			return writeServiceError(c, log, err)
		}
		setSessionCookie(c, token, int(ttl.Seconds()), secure)
		return WriteJSON(c, http.StatusOK, userResponse{User: u})
	}
}

// logout: POST /api/auth/logout (girisli). Oturum silinir, cookie temizlenir.
func logout(a *service.AuthService, secure bool, log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		if token := c.Cookies(sessionCookieName); token != "" {
			if err := a.Logout(c.Context(), token); err != nil {
				return writeServiceError(c, log, err)
			}
		}
		setSessionCookie(c, "", -1, secure)
		return c.SendStatus(http.StatusNoContent)
	}
}

// me: GET /api/me (girisli).
func me(c fiber.Ctx) error {
	return WriteJSON(c, http.StatusOK, userResponse{User: userFrom(c)})
}

// RequireAuth, gecerli oturumu olmayan istegi 401 ile durdurur ve kullaniciyi
// istegin Locals'ina koyar. Korunan uclar bu middleware'i tasir.
func RequireAuth(a *service.AuthService, log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		u, err := a.Authenticate(c.Context(), c.Cookies(sessionCookieName))
		if err != nil {
			return writeServiceError(c, log, err)
		}
		c.Locals(userKey, u)
		return c.Next()
	}
}

// userFrom, RequireAuth'un koydugu kullaniciyi doner; yoksa sifir deger.
func userFrom(c fiber.Ctx) domain.User {
	u, _ := c.Locals(userKey).(domain.User)
	return u
}

// writeServiceError, service hatalarini tek yerde HTTP cevabina esler.
// Taninmayan hata 500 olur; ayrintisi istemciye gitmez, loga yazilir.
func writeServiceError(c fiber.Ctx, log *slog.Logger, err error) error {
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
		return nil
	case errors.Is(err, service.ErrForbidden):
		return WriteError(c, http.StatusForbidden, "forbidden", "Bu islem icin yetkiniz yok", nil)
	case errors.Is(err, service.ErrNotFound):
		return WriteError(c, http.StatusNotFound, "not_found", "Boyle bir kayit yok", nil)
	case errors.Is(err, service.ErrVersionConflict):
		return WriteError(c, http.StatusConflict, "version_conflict", "Kampanya baska bir yerde degisti; sayfayi yenileyin", nil)
	case errors.Is(err, service.ErrInvalidState):
		return WriteError(c, http.StatusConflict, "invalid_state", "Kampanyanin durumu bu isleme uygun degil", nil)
	case errors.As(err, &blocked):
		return WriteError(c, http.StatusUnprocessableEntity, "submit_blocked", "Kampanya onaya gonderilemez", blocked.Reasons)
	case errors.As(err, &segInvalid):
		return WriteError(c, http.StatusUnprocessableEntity, "segment_invalid", "Brief'ten gecerli bir segment cikarilamadi", segmentFields(segInvalid.Errors))
	case errors.As(err, &ruleInvalid):
		return WriteError(c, http.StatusUnprocessableEntity, "rule_invalid", "Kural gecersiz", segmentFields(ruleInvalid.Errors))
	case errors.As(err, &sugInvalid):
		return WriteError(c, http.StatusUnprocessableEntity, "suggestion_invalid", "Oneri segmente eklenemez", segmentFields(sugInvalid.Errors))
	case errors.As(err, &renderLimit):
		return WriteError(c, http.StatusUnprocessableEntity, "render_too_long", "Bir alicinin mesaji karakter sinirini asiyor",
			map[string]string{renderLimit.Field: fmt.Sprintf("%d/%d", renderLimit.Length, renderLimit.Limit)})
	case errors.As(err, &audEmpty):
		return WriteError(c, http.StatusUnprocessableEntity, "audience_empty", "Secili bir kanalda izinli alici kalmadi",
			map[string]string{"audience." + audEmpty.Channel: "empty"})
	case errors.Is(err, service.ErrMockUnsupportedBrief):
		return WriteError(c, http.StatusUnprocessableEntity, "mock_unsupported_brief", "Mock modu brief'te katalogdaki kriterlerden hicbirini bulamadi", nil)
	case errors.Is(err, service.ErrLLMRefused):
		return WriteError(c, http.StatusUnprocessableEntity, "llm_refused", "Model bu istegi yanitlamadi", nil)
	case errors.Is(err, service.ErrLLMTruncated):
		return WriteError(c, http.StatusBadGateway, "llm_truncated", "Model cevabi tamamlayamadi", nil)
	case errors.Is(err, service.ErrLLMUnavailable):
		log.Warn("llm ulasilamadi", "error", err)
		return WriteError(c, http.StatusBadGateway, "llm_unavailable", "Modele su an ulasilamiyor", nil)
	case errors.Is(err, service.ErrLLMTimeout):
		return WriteError(c, http.StatusGatewayTimeout, "llm_timeout", "Model zamaninda cevap vermedi", nil)
	case errors.As(err, &verr):
		return WriteError(c, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", verr.Fields)
	case errors.As(err, &tooMany):
		secs := int(math.Ceil(tooMany.RetryAfter.Seconds()))
		c.Set(fiber.HeaderRetryAfter, strconv.Itoa(max(secs, 1)))
		return WriteError(c, http.StatusTooManyRequests, "too_many_attempts", "Cok fazla deneme; biraz sonra tekrar deneyin", nil)
	case errors.Is(err, service.ErrInvalidCredentials):
		return WriteError(c, http.StatusUnauthorized, "invalid_credentials", "E-posta veya sifre hatali", nil)
	case errors.Is(err, service.ErrUnauthenticated):
		return WriteError(c, http.StatusUnauthorized, "unauthenticated", "Giris yapmaniz gerekiyor", nil)
	default:
		log.Error("beklenmeyen service hatasi", "error", err)
		return WriteError(c, http.StatusInternalServerError, "internal", "Beklenmeyen bir hata olustu", nil)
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
