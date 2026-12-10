package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/delivery"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/metrics"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// completeEvery: bitmis kampanyalarin completed yapilma sikligi.
const completeEvery = 2 * time.Second

// runWorker kanal basina bir dispatcher, bitis kontrolu ve ops sunucusunu
// (healthz, readyz, metrics) calistirir. ctx iptal edilince yeni claim durur;
// suren gonderimler en fazla shutdownTimeout beklenir, lock'lar birakilir.
func runWorker(ctx context.Context, cfg config.Config, log *slog.Logger) error {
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
	store := repository.NewDeliveryStore(pool)
	reg := metrics.NewRegistry()
	m := delivery.NewMetrics(reg, store, clk)
	provider := delivery.NewHTTPProvider(cfg.Delivery.ProviderURL, cfg.Delivery.ProviderTimeout, clk)

	srv := newHTTPServer(cfg.HTTPAddr, handler.NewOpsRouter(
		service.NewDBReadiness(g, readyTimeout), reg))
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

	runCtx, stopRun := context.WithCancel(ctx)
	defer stopRun()
	var wg sync.WaitGroup
	for _, ch := range domain.Channels() {
		d := delivery.NewDispatcher(delivery.DispatcherConfig{Channel: ch, DatabaseURL: cfg.DatabaseURL, Delivery: cfg.Delivery},
			store, provider, delivery.NewLimiter(cfg.Delivery.RatePerSec, cfg.Delivery.Burst, clk.Now()),
			clk, m, log, rand.Float64)
		wg.Add(1)
		go func() {
			defer wg.Done()
			d.Run(runCtx)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		delivery.RunCompleter(runCtx, store, clk, completeEvery, log)
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		delivery.RunScheduler(runCtx, store, clk, cfg.Delivery.SchedulePoll, log)
	}()
	// Config LogValue ile yazilir: API key degeri hicbir zaman loga dusmez.
	log.Info("worker basladi", "addr", ln.Addr().String(), "config", cfg)

	var serveErr error
	select {
	case serveErr = <-errCh:
	case <-ctx.Done():
	}
	log.Info("worker kapaniyor")
	stopRun()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(shutdownTimeout):
		// Lock baglantilari surecle kapanir; yarim kalan satirlar lease dolunca yeniden claim edilir.
		log.Warn("suren gonderimler zamaninda bitmedi")
	}
	if serveErr != nil {
		return serveErr
	}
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
