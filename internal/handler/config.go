package handler

import (
	"net/http"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// getConfig: GET /api/config. Arayuz "Mock LLM modu" etiketini buna gore gosterir.
func getConfig(s *service.ConfigService) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, s.Public())
	}
}
