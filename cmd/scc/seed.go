package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed/campaigns"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// runSeed, demo verisini yazar. Veri varsa ve reset istenmediyse dokunmaz.
func runSeed(ctx context.Context, cfg config.Config, log *slog.Logger, reset bool) error {
	openCtx, cancel := context.WithTimeout(ctx, dbOpenTimeout)
	pool, err := db.OpenPool(openCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()

	clk := clock.System{}
	s := seed.Seeder{Store: repository.NewSeedStore(pool), Clock: clk, DemoPassword: cfg.Seed.DemoPassword,
		Customers: seed.DefaultCustomers}
	sum, err := s.Run(ctx, reset)
	if err != nil {
		return err
	}
	if sum.Skipped {
		log.Info("seed: kullanicilar ve musteriler zaten var (sifirlamak icin: make reseed)")
	} else {
		log.Info("seed tamam", "reset", reset, "users", sum.Users, "customers", sum.Customers,
			"events", sum.Events, "anchor", sum.Anchor.Format(time.DateOnly))
	}

	// Kampanyalar ayri bolumdur: kullanicilar varken de eksikse eklenir. Gercek
	// API modunda da mock LLM kullanilir; seed API'ye para harcamaz.
	demo := fake.Demo(0)
	store := repository.NewCampaignStore(pool)
	svc := service.NewCampaignService(store,
		service.NewAudienceService(repository.NewAudienceStore(pool), clk, cfg.Location),
		service.NewSegmentGenerator(demo, clk), service.NewContentGenerator(demo, clk), clk, log)
	n, err := campaigns.Seed(ctx, svc, repository.NewUserStore(pool), store)
	if err != nil {
		// Demo kampanyalar istege baglidir; yazilamamasi uygulamanin acilmasini
		// engellemez. Tipik neden: eski bir seed'in musteri verisi (make reseed).
		log.Warn("seed: demo kampanyalar yazilamadi (yenilemek icin: make reseed)", "error", err)
		return nil
	}
	if n == 0 {
		log.Info("seed: kampanyalar zaten var")
	} else {
		log.Info("seed: demo kampanyalar yazildi", "campaigns", n)
	}
	return nil
}
