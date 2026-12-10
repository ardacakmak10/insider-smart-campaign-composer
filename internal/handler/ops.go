package handler

import (
	"net/http"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// Bu uclar compose agi icinde kullanilir; nginx disari acmaz (bolum 13).

// healthz: surec ayakta mi. DB'ye bakmaz; DB gecici olarak yoksa container
// yeniden baslatilmasin diye.
func healthz(c fiber.Ctx) error {
	return WriteJSON(c, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz: istek almaya hazir mi (DB erisilebilir ve migration'lar guncel).
func readyz(ready service.ReadinessChecker) fiber.Handler {
	return func(c fiber.Ctx) error {
		if err := ready.Ready(c.Context()); err != nil {
			return WriteError(c, http.StatusServiceUnavailable, "not_ready", err.Error(), nil)
		}
		return WriteJSON(c, http.StatusOK, map[string]string{"status": "ready"})
	}
}

// metricsHandler Prometheus'un kendi HTTP handler'ini Fiber'e baglar.
func metricsHandler(reg *prometheus.Registry) fiber.Handler {
	return adaptor.HTTPHandler(promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
}
