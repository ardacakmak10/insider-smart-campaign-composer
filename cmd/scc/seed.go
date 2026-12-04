package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
)

// runSeed, demo verisini yazar. Veri varsa ve reset istenmediyse dokunmaz.
func runSeed(ctx context.Context, cfg config.Config, log *slog.Logger, reset bool) error {
	openCtx, cancel := context.WithTimeout(ctx, dbOpenTimeout)
	pool, err := db.Open(openCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()

	s := seed.Seeder{Store: repository.NewSeedStore(pool), Clock: clock.System{}, DemoPassword: cfg.Seed.DemoPassword,
		Customers: seed.DefaultCustomers}
	sum, err := s.Run(ctx, reset)
	if err != nil {
		return err
	}
	if sum.Skipped {
		log.Info("seed atlandi: veri zaten var (sifirlamak icin: make reseed)")
		return nil
	}
	log.Info("seed tamam", "reset", reset, "users", sum.Users, "customers", sum.Customers,
		"events", sum.Events, "anchor", sum.Anchor.Format(time.DateOnly))
	return nil
}
