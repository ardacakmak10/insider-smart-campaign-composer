package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// Deps, router'in ihtiyac duydugu service'lerdir. Yeni bir ozellik geldikce
// buraya kendi service'i eklenir.
type Deps struct {
	Config    *service.ConfigService
	Readiness service.ReadinessChecker
	Metrics   *prometheus.Registry
	Logger    *slog.Logger

	Auth         *service.AuthService
	SessionTTL   time.Duration
	CookieSecure bool

	Campaigns *service.CampaignService
	Stats     *service.StatsService
	// StatsInterval canli ozetin gonderilme araligi; 0 ise 1 sn.
	StatsInterval time.Duration
	// SSEHeartbeat icerik akisinda bos bekleme yorumlarinin araligi; 0 ise 15 sn.
	SSEHeartbeat time.Duration
	// Shutdown kapaninca acik canli ozet akislari biter; kapanis onlari beklemez.
	Shutdown <-chan struct{}
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(RequestID, Recover(d.Logger))

	r.Get("/healthz", healthz)
	r.Get("/readyz", readyz(d.Readiness))
	r.Method(http.MethodGet, "/metrics", metricsHandler(d.Metrics))

	r.Route("/api", func(api chi.Router) {
		// Recover, AccessLog'un icinde de calisir: panik olan istek de 500
		// statusuyle access loga duser. Distaki Recover /api disini korur.
		api.Use(AccessLog(d.Logger), Recover(d.Logger), RequireJSON)
		api.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			WriteError(w, http.StatusNotFound, "not_found", "Boyle bir adres yok", nil)
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
			WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Bu adres bu metodu desteklemiyor", nil)
		})

		api.Get("/config", getConfig(d.Config))
		api.Post("/auth/login", login(d.Auth, d.SessionTTL, d.CookieSecure, d.Logger))

		api.Group(func(authed chi.Router) {
			authed.Use(RequireAuth(d.Auth, d.Logger))
			authed.Post("/auth/logout", logout(d.Auth, d.CookieSecure, d.Logger))
			authed.Get("/me", me)
			authed.Route("/campaigns", campaignAPI{svc: d.Campaigns, statsSvc: d.Stats, statsEvery: d.StatsInterval, shutdown: d.Shutdown, log: d.Logger, heartbeat: d.SSEHeartbeat}.routes)
		})
	})

	return r
}

// NewOpsRouter yalnizca saglik ve metrik uclarini sunar; worker bunu kullanir.
// /api yoktur.
func NewOpsRouter(ready service.ReadinessChecker, reg *prometheus.Registry) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", healthz)
	r.Get("/readyz", readyz(ready))
	r.Method(http.MethodGet, "/metrics", metricsHandler(reg))
	return r
}
