package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/metrics"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

const (
	dbOpenTimeout   = 10 * time.Second
	readyTimeout    = 2 * time.Second
	shutdownTimeout = 10 * time.Second
)

// runAPI, HTTP sunucusunu baslatir ve ctx iptal edilene (SIGTERM) kadar calisir.
// Iptalde suren isteklerin bitmesi icin en fazla shutdownTimeout bekler.
func runAPI(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	// Once port: doluysa DB'ye hic gitmeden ve "basladi" demeden hata verilir.
	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("port dinlenemiyor: %w", err)
	}
	defer ln.Close()

	clk := clock.System{}
	g, closeDB, err := openDB(ctx, cfg, clk)
	if err != nil {
		return err
	}
	defer closeDB()
	authSvc := service.NewAuthService(repository.NewUserStore(g), repository.NewSessionStore(g),
		clk, cfg.Session.TTL, service.NewLoginLimiter(cfg.Auth.LoginAttemptsPerMin, clk))
	llmClient := newLLMClient(cfg.LLM)
	campaignStore := repository.NewCampaignStore(g)
	campaigns := service.NewCampaignService(campaignStore,
		service.NewAudienceService(repository.NewAudienceStore(g), clk, cfg.Location),
		service.NewSegmentGenerator(llmClient, clk), service.NewContentGenerator(llmClient, clk), clk, log)

	// Kapanis acik canli ozet akislarini once kapatir; yoksa kapanis onlari bekler.
	streams := make(chan struct{})
	app := handler.NewRouter(handler.Deps{
		Shutdown:     streams,
		Config:       service.NewConfigService(cfg),
		Readiness:    service.NewDBReadiness(g, readyTimeout),
		Metrics:      metrics.NewRegistry(),
		Logger:       log,
		Auth:         authSvc,
		SessionTTL:   cfg.Session.TTL,
		CookieSecure: cfg.Session.CookieSecure,
		Campaigns:    campaigns,
		Stats:        service.NewStatsService(campaignStore, repository.NewStatsStore(g), clk, cfg.Delivery.RatePerSec),
	})
	app.Hooks().OnPreShutdown(func() error { close(streams); return nil })

	errCh := serve(app, ln)
	// Config LogValue ile yazilir: API key degeri hicbir zaman loga dusmez.
	log.Info("api basladi", "addr", ln.Addr().String(), "llm_mode", cfg.LLM.Mode, "config", cfg)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("api kapaniyor")
	return shutdown(app, errCh)
}

// serve app'i ln'de arka planda calistirir; donen kanal sunucu durunca
// Listener'in sonucunu tasir.
func serve(app *fiber.App, ln net.Listener) <-chan error {
	errCh := make(chan error, 1)
	go func() { errCh <- app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
	return errCh
}

// shutdown suren isteklerin bitmesi icin en fazla shutdownTimeout bekler ve
// sunucunun cikis hatasini doner.
func shutdown(app *fiber.App, errCh <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := app.ShutdownWithContext(ctx); err != nil {
		return err
	}
	return <-errCh
}
