package handler

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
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

// newApp ortak Fiber ayarlaridir: govde siniri, tek hata formati,
// handler'dan sonra da kullanilan degerler icin kopyalanan dizeler ve
// sunucunun zaman asimlari:
//   - ReadTimeout: istegin (baslik ve govde) okunmasi; yavas gonderen istemci
//     baglanti tutamaz. Cevabin yazilmasini sinirlamaz: SSE akislari uzun surer.
//   - IdleTimeout: bos keep-alive baglantilari kapanir.
//   - WriteTimeout bilerek yok: SSE cevaplari uzun surer.
func newApp(log *slog.Logger) *fiber.App {
	return fiber.New(fiber.Config{
		AppName:      "scc",
		BodyLimit:    maxBodyBytes,
		ErrorHandler: newErrorHandler(log),
		Immutable:    true,
		ReadTimeout:  readTimeout,
		IdleTimeout:  idleTimeout,
	})
}

const (
	readTimeout = 5 * time.Second
	idleTimeout = 120 * time.Second
)

func NewRouter(d Deps) *fiber.App {
	app := newApp(d.Logger)
	app.Use(RequestID, Recover(d.Logger))

	app.Get("/healthz", healthz)
	app.Get("/readyz", readyz(d.Readiness))
	app.Get("/metrics", metricsHandler(d.Metrics))

	// Recover, AccessLog'un icinde de calisir: panik olan istek de 500
	// statusuyle access loga duser. Distaki Recover /api disini korur.
	api := app.Group("/api", AccessLog(d.Logger), Recover(d.Logger), shutdownContext(d.Shutdown), RequireJSON)
	api.Get("/config", getConfig(d.Config))
	api.Post("/auth/login", login(d.Auth, d.SessionTTL, d.CookieSecure, d.Logger))

	// Fiber'de grup middleware'i yol onekine gore calisir; girisli uclar
	// kendi middleware'ini tasir ki /api/config ve /api/auth/login acik kalsin.
	authed := RequireAuth(d.Auth, d.Logger)
	api.Post("/auth/logout", authed, logout(d.Auth, d.CookieSecure, d.Logger))
	api.Get("/me", authed, me)
	campaignAPI{svc: d.Campaigns, statsSvc: d.Stats, statsEvery: d.StatsInterval, shutdown: d.Shutdown,
		log: d.Logger, heartbeat: d.SSEHeartbeat}.routes(api.Group("/campaigns", authed))

	return app
}

// NewOpsRouter yalnizca saglik ve metrik uclarini sunar; worker bunu kullanir.
// /api yoktur.
func NewOpsRouter(ready service.ReadinessChecker, reg *prometheus.Registry, log *slog.Logger) *fiber.App {
	app := newApp(log)
	app.Get("/healthz", healthz)
	app.Get("/readyz", readyz(ready))
	app.Get("/metrics", metricsHandler(reg))
	return app
}

// shutdownContext istegin context'ini kapanista iptal edilen bir context yapar.
// Fiber (fasthttp) istemci gidince context'i iptal etmez; c.Context() varsayilan
// olarak context.Background()'dir. Boylece en azindan kapanista suren LLM
// cagrilari ve icerik akislari durur, kapanis LLM_TIMEOUT kadar beklemez.
// Istemcinin gitmesi yalniz akislarda, bir sonraki yazimda fark edilir (D81).
func shutdownContext(done <-chan struct{}) fiber.Handler {
	ctx := context.Background()
	if done != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		go func() { <-done; cancel() }()
	}
	return func(c fiber.Ctx) error {
		c.SetContext(ctx)
		return c.Next()
	}
}
