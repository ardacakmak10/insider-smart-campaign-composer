package handler

import (
	"net/http"

	"github.com/gofiber/fiber/v3"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// getConfig: GET /api/config. Arayuz "Mock LLM modu" etiketini buna gore gosterir.
func getConfig(s *service.ConfigService) fiber.Handler {
	return func(c fiber.Ctx) error {
		return WriteJSON(c, http.StatusOK, s.Public())
	}
}
