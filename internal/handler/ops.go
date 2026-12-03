package handler

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// Bu uclar compose agi icinde kullanilir; nginx disari acmaz (bolum 13).

// healthz: surec ayakta mi. DB'ye bakmaz; DB gecici olarak yoksa container
// yeniden baslatilmasin diye.
func healthz(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz: istek almaya hazir mi (DB erisilebilir ve migration'lar guncel).
func readyz(ready service.ReadinessChecker) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := ready.Ready(r.Context()); err != nil {
			WriteError(w, http.StatusServiceUnavailable, "not_ready", err.Error(), nil)
			return
		}
		WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}

func metricsHandler(reg *prometheus.Registry) http.Handler {
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
}
