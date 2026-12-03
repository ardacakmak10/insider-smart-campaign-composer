package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/metrics"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

const (
	dbOpenTimeout   = 10 * time.Second
	readyTimeout    = 2 * time.Second
	shutdownTimeout = 10 * time.Second
)

// runAPI, HTTP sunucusunu baslatir ve ctx iptal edilene (SIGTERM) kadar calisir.
// Iptalde suren isteklerin bitmesi icin en fazla shutdownTimeout bekler.
func runAPI(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	openCtx, cancel := context.WithTimeout(ctx, dbOpenTimeout)
	pool, err := db.Open(openCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: handler.NewRouter(handler.Deps{
			Config:    service.NewConfigService(cfg),
			Readiness: service.NewDBReadiness(pool, migrations.FS, readyTimeout),
			Metrics:   metrics.NewRegistry(),
			Logger:    log,
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	// Config LogValue ile yazilir: API key degeri hicbir zaman loga dusmez.
	log.Info("api basladi", "llm_mode", cfg.LLM.Mode, "config", cfg)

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
