package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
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

	openCtx, cancel := context.WithTimeout(ctx, dbOpenTimeout)
	pool, err := db.OpenPool(openCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()

	clk := clock.System{}
	// Plan 20 gecisi: GORM baglantisi pgx havuzunun yanindadir (Task 6'da tek kalir).
	g, closeDB, err := openDB(ctx, cfg, clk)
	if err != nil {
		return err
	}
	defer closeDB()
	authSvc := service.NewAuthService(repository.NewUserStore(pool), repository.NewSessionStore(pool),
		clk, cfg.Session.TTL, service.NewLoginLimiter(cfg.Auth.LoginAttemptsPerMin, clk))
	llmClient := newLLMClient(cfg.LLM)
	campaignStore := repository.NewCampaignStore(pool)
	campaigns := service.NewCampaignService(campaignStore,
		service.NewAudienceService(repository.NewAudienceStore(pool), clk, cfg.Location),
		service.NewSegmentGenerator(llmClient, clk), service.NewContentGenerator(llmClient, clk), clk, log)

	// Shutdown acik canli ozet akislarini kapatir; yoksa kapanis onlari bekler.
	streams := make(chan struct{})
	srv := newHTTPServer(cfg.HTTPAddr, handler.NewRouter(handler.Deps{
		Shutdown:     streams,
		Config:       service.NewConfigService(cfg),
		Readiness:    service.NewDBReadiness(g, readyTimeout),
		Metrics:      metrics.NewRegistry(),
		Logger:       log,
		Auth:         authSvc,
		SessionTTL:   cfg.Session.TTL,
		CookieSecure: cfg.Session.CookieSecure,
		Campaigns:    campaigns,
		Stats:        service.NewStatsService(campaignStore, repository.NewStatsStore(pool), clk, cfg.Delivery.RatePerSec),
	}))
	srv.RegisterOnShutdown(func() { close(streams) })

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	// Config LogValue ile yazilir: API key degeri hicbir zaman loga dusmez.
	log.Info("api basladi", "addr", ln.Addr().String(), "llm_mode", cfg.LLM.Mode, "config", cfg)

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	log.Info("api kapaniyor")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newHTTPServer, sunucunun zaman asimlarini tek yerde toplar.
//   - ReadHeaderTimeout: basligi yavas gonderen istemci baglanti tutamaz.
//   - IdleTimeout: bos keep-alive baglantilari kapanir.
//   - ReadTimeout ve WriteTimeout bilerek yok: SSE cevaplari uzun surer ve
//     Go'da ReadTimeout dolunca istegin context'i iptal olabilir. Yavas govde
//     gonderen istemciye karsi nginx istegi tamponlar.
func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}
