package seed

import (
	"context"
	"fmt"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

type Seeder struct {
	Store        repository.SeedStore
	Clock        clock.Clock
	DemoPassword string
	// Customers: uretilecek musteri sayisi, > 0 (scc seed: DefaultCustomers).
	Customers int
}

// Summary, bir seed calismasinin sonucudur. Skipped: veri zaten vardi, hicbir
// sey yazilmadi.
type Summary struct {
	Skipped   bool
	Users     int
	Customers int
	Events    int
	Anchor    time.Time
}

// Run, demo verisini yazar. reset=false iken kullanici varsa dokunmaz; boylece
// her `docker compose up`ta guvenle calisir. reset=true once her seyi siler.
// Tamami tek transaction'dadir: yarida kalan seed yarim veri birakmaz.
func (s Seeder) Run(ctx context.Context, reset bool) (Summary, error) {
	if s.Customers <= 0 {
		return Summary{}, fmt.Errorf("musteri sayisi pozitif olmali (verilen: %d)", s.Customers)
	}
	var sum Summary
	err := s.Store.WithTx(ctx, func(tx repository.SeedTx) error {
		if reset {
			if err := tx.Reset(ctx); err != nil {
				return err
			}
		} else {
			has, err := tx.HasUsers(ctx)
			if err != nil {
				return err
			}
			if has {
				sum.Skipped = true
				return nil
			}
		}

		now := s.Clock.Now()
		for _, a := range DemoAccounts() {
			hash, err := auth.HashPassword(s.DemoPassword)
			if err != nil {
				return err
			}
			if err := tx.InsertUser(ctx, a.Email, a.Name, hash, a.Roles, now); err != nil {
				return fmt.Errorf("demo hesabi yazilamadi: %w", err)
			}
			sum.Users++
		}

		// Anchor: bugunun basi (UTC). Olaylar buna gore "son 30 gun" vb. dagilir;
		// gunler gectikce pencereler kayar, `make reseed` veriyi tazeler.
		sum.Anchor = now.UTC().Truncate(24 * time.Hour)
		data := Generate(s.Customers, sum.Anchor)
		if err := tx.CopyCustomers(ctx, data.Customers); err != nil {
			return fmt.Errorf("musteriler yazilamadi: %w", err)
		}
		if err := tx.CopyEvents(ctx, data.Events); err != nil {
			return fmt.Errorf("musteri olaylari yazilamadi: %w", err)
		}
		sum.Customers, sum.Events = len(data.Customers), len(data.Events)
		return nil
	})
	if err != nil {
		return Summary{}, err
	}
	return sum, nil
}
