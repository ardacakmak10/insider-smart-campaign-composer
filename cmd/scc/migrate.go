package main

import (
	"log/slog"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

// runMigrate, binary'ye gomulu tum migration'lari uygular. Zaten guncelse
// bir sey yapmaz. compose'da api bu komut basariyla bitince baslar.
func runMigrate(cfg config.Config, log *slog.Logger) error {
	if err := db.MigrateUp(cfg.DatabaseURL, migrations.FS); err != nil {
		return err
	}
	log.Info("migration tamam")
	return nil
}
