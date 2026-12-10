package main

import (
	"context"

	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
)

// openDB, GORM baglantisini dbOpenTimeout icinde kurar; donen close baglantiyi kapatir.
func openDB(ctx context.Context, cfg config.Config, clk clock.Clock) (*gorm.DB, func(), error) {
	openCtx, cancel := context.WithTimeout(ctx, dbOpenTimeout)
	defer cancel()
	g, err := db.Open(openCtx, cfg.DatabaseURL, clk)
	if err != nil {
		return nil, nil, err
	}
	return g, func() {
		if sqlDB, err := g.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}, nil
}
