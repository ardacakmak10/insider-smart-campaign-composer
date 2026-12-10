package main

import (
	"context"
	"log/slog"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
)

// runMigrate, binary'deki tum migration adimlarini (migrations paketi) uygular. Zaten guncelse
// bir sey yapmaz. compose'da api bu komut basariyla bitince baslar.
func runMigrate(cfg config.Config, log *slog.Logger) error {
	ctx := context.Background()
	g, closeDB, err := openDB(ctx, cfg, clock.System{})
	if err != nil {
		return err
	}
	defer closeDB()
	if err := db.MigrateUp(ctx, g); err != nil {
		return err
	}
	log.Info("migration tamam")
	return nil
}
