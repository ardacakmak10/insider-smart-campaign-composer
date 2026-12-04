package seed

import (
	"context"
	"fmt"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

type Seeder struct {
	Store        repository.SeedStore
	Clock        clock.Clock
	DemoPassword string
}

// Summary, bir seed calismasinin sonucudur. Skipped: veri zaten vardi, hicbir
// sey yazilmadi.
type Summary struct {
	Skipped bool
	Users   int
}

// Run, demo verisini yazar. reset=false iken kullanici varsa dokunmaz; boylece
// her `docker compose up`ta guvenle calisir. reset=true once her seyi siler.
// Tamami tek transaction'dadir: yarida kalan seed yarim veri birakmaz.
func (s Seeder) Run(ctx context.Context, reset bool) (Summary, error) {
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
		return nil
	})
	if err != nil {
		return Summary{}, err
	}
	return sum, nil
}
