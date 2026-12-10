package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// maxBodyBytes, JSON govdelerinin ust siniridir (fiber.Config.BodyLimit; asan
// istek 413 payload_too_large olur). nginx 1m'de keser; bu ikinci savunma
// hattidir (api dogrudan cagrildiginda da gecerli).
const maxBodyBytes = 1 << 20

// decodeJSON, govdeyi v'ye okur. Bozuk govdede 400 invalid_json yazar ve false doner.
func decodeJSON(c fiber.Ctx, v any) bool {
	if err := json.Unmarshal(c.Body(), v); err != nil {
		_ = WriteError(c, http.StatusBadRequest, "invalid_json", "Istek govdesi gecerli JSON degil", nil)
		return false
	}
	return true
}

// emptyBody alan beklemeyen uclar icindir: govde yok, bos ya da {} olabilir.
// Bozuk JSON 400 invalid_json, bilinen olmayan her alan 422 validation_error.
func emptyBody(c fiber.Ctx) bool {
	b := c.Body()
	if len(bytes.TrimSpace(b)) == 0 {
		return true
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		_ = WriteError(c, http.StatusBadRequest, "invalid_json", "Istek govdesi gecerli JSON degil", nil)
		return false
	}
	if len(fields) > 0 {
		out := map[string]string{}
		for k := range fields {
			out[k] = "desteklenmiyor"
		}
		_ = WriteError(c, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", out)
		return false
	}
	return true
}

// clientIP, istegi yapan istemcinin IP'sidir. nginx X-Forwarded-For'u
// $remote_addr ile ezer (istemcinin gonderdigi deger gecmez); api dogrudan
// cagrilirsa baglantinin uzak adresi kullanilir.
func clientIP(c fiber.Ctx) string {
	if xff := c.Get(fiber.HeaderXForwardedFor); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if ip := strings.TrimSpace(first); ip != "" {
			return ip
		}
	}
	return c.IP()
}
