package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/gofiber/fiber/v3"
)

// RequireJSON, govdeli durum degistiren isteklerde Content-Type'in
// application/json olmasini zorunlu kilar. Basit bir HTML formu bu basligi
// gonderemedigi icin SameSite cookie'ye ek bir CSRF savunmasidir (D4).
func RequireJSON(c fiber.Ctx) error {
	switch c.Method() {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		if len(c.Body()) > 0 && !isJSON(c.Get(fiber.HeaderContentType)) {
			return WriteError(c, http.StatusUnsupportedMediaType, "unsupported_media_type",
				"Content-Type application/json olmali", nil)
		}
	}
	return c.Next()
}

func isJSON(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && mt == "application/json"
}

type ctxKey int

const requestIDKey ctxKey = 0

// safeRequestID, istemcinin gonderebilecegi kimlik bicimidir. Disindaki her
// deger yok sayilir; boylece cevap basligina ve loglara rastgele bayt gitmez.
var safeRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestID, her istege bir kimlik verir: istemci gecerli bir X-Request-ID
// gonderdiyse o, gondermediyse rastgele bir deger. Kimlik cevap basligina ve
// log satirlarina yazilir.
func RequestID(c fiber.Ctx) error {
	id := c.Get(fiber.HeaderXRequestID)
	if !safeRequestID.MatchString(id) {
		id = newRequestID()
	}
	c.Set(fiber.HeaderXRequestID, id)
	c.Locals(requestIDKey, id)
	return c.Next()
}

// RequestIDFrom, istegin kimligini doner; yoksa bos string.
func RequestIDFrom(c fiber.Ctx) string {
	id, _ := c.Locals(requestIDKey).(string)
	return id
}

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Recover, handler'daki bir panigi yakalar, ayrintisini (stack dahil) loglar ve
// istemciye ayrinti sizdirmadan tek formatta 500 doner. Akan cevaplarin
// (SSE) panigi akisin kendi icinde yakalanir (streamSSE).
func Recover(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) (err error) {
		defer func() {
			if p := recover(); p != nil {
				log.Error("panic", "panic", fmt.Sprint(p), "path", c.Path(),
					"request_id", RequestIDFrom(c), "stack", string(debug.Stack()))
				err = WriteError(c, http.StatusInternalServerError, "internal", "Beklenmeyen bir hata olustu", nil)
			}
		}()
		return c.Next()
	}
}

// AccessLog, her istegi tek satir olarak loglar. Sorgu dizesi loglanmaz;
// icinde kisisel veri olabilir (D23). Zincirden donen hata once Fiber'in hata
// yakalayicisiyla cevaba cevrilir: loglanan status istemcinin gordugudur.
func AccessLog(log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		// Istek suresi olcumu; is mantigi degil, clock gerekmez.
		start := time.Now() //nolint:forbidigo
		if err := c.Next(); err != nil {
			if herr := c.App().ErrorHandler(c, err); herr != nil {
				return herr
			}
		}
		log.Info("http",
			"method", c.Method(),
			"path", c.Path(),
			"status", c.Response().StatusCode(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", RequestIDFrom(c),
		)
		return nil
	}
}
