// Command mockprovider, SMS ve e-posta saglayicisinin sahte halidir (bolum 10.2).
// Ayarlar MOCK_* ortam degiskenlerinden okunur (.env.example).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/mockprovider"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/logger"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "mockprovider:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := mockprovider.LoadConfig(os.Getenv)
	if err != nil {
		return fmt.Errorf("config hatali: %w", err)
	}
	log := logger.New(os.Stdout, slog.LevelInfo)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           mockprovider.New(cfg, clock.System{}, log),
		ReadHeaderTimeout: 5 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	log.Info("mock provider basladi", "addr", cfg.Addr, "fail_rate", cfg.FailRate,
		"rate_limit_rate", cfg.RateLimitRate, "lost_rate", cfg.LostRate)
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
