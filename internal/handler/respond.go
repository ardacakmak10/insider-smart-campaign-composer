// Package handler, HTTP katmanidir (Fiber): istegi okur, service'i cagirir,
// cevabi yazar. Is mantigi ve SQL burada olmaz.
package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gofiber/fiber/v3"
)

// errorBody, tum hata cevaplarinin tek formatidir (tasarim dokumani bolum 8):
// { "error": { "code": "...", "message": "...", "fields": { ... } } }
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// WriteJSON v'yi JSON olarak yazar. Content-Type tam olarak application/json'dur
// (Fiber varsayilan olarak charset ekler; istemci ve testler sade degeri bekler).
func WriteJSON(c fiber.Ctx, status int, v any) error {
	return c.Status(status).JSON(v, fiber.MIMEApplicationJSON)
}

func WriteError(c fiber.Ctx, status int, code, message string, fields map[string]string) error {
	return WriteJSON(c, status, errorBody{Error: errorDetail{Code: code, Message: message, Fields: fields}})
}

// newErrorHandler Fiber'in hata yakalayicisidir: handler'larin dondurdugu ve
// Fiber'in kendi urettigi (eslesmeyen yol, yanlis metot, cok buyuk govde)
// hatalari tek hata formatina cevirir. Taninmayan hata 500'dur ve loglanir.
func newErrorHandler(log *slog.Logger) fiber.ErrorHandler {
	return func(c fiber.Ctx, err error) error {
		var fe *fiber.Error
		if !errors.As(err, &fe) {
			log.Error("beklenmeyen handler hatasi", "error", err, "path", c.Path(), "request_id", RequestIDFrom(c))
			return WriteError(c, http.StatusInternalServerError, "internal", "Beklenmeyen bir hata olustu", nil)
		}
		switch fe.Code {
		case http.StatusNotFound:
			return WriteError(c, fe.Code, "not_found", "Boyle bir adres yok", nil)
		case http.StatusMethodNotAllowed:
			return WriteError(c, fe.Code, "method_not_allowed", "Bu adres bu metodu desteklemiyor", nil)
		case http.StatusRequestEntityTooLarge:
			return WriteError(c, fe.Code, "payload_too_large", "Istek govdesi cok buyuk", nil)
		case http.StatusBadRequest:
			return WriteError(c, fe.Code, "invalid_request", "Istek okunamadi", nil)
		}
		if fe.Code >= http.StatusInternalServerError {
			log.Error("sunucu hatasi", "error", err, "path", c.Path(), "request_id", RequestIDFrom(c))
			return WriteError(c, http.StatusInternalServerError, "internal", "Beklenmeyen bir hata olustu", nil)
		}
		return WriteError(c, fe.Code, "invalid_request", "Istek islenemedi", nil)
	}
}
