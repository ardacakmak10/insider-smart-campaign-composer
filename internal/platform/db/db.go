// Package db, GORM baglantisini ve migration calistiriciyi saglar.
package db

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
)

// Open, GORM baglantisini kurar ve veritabanina gercekten ulasilabildigini ping
// ile dogrular. Zaman clock'tan gelir (D27); GORM logger kapali, sorgu ve
// parametreler loglanmaz (D23).
func Open(ctx context.Context, url string, clk clock.Clock) (*gorm.DB, error) {
	g, err := gorm.Open(postgres.Open(url), &gorm.Config{
		NowFunc:                func() time.Time { return clk.Now() },
		Logger:                 logger.Discard,
		SkipDefaultTransaction: true,
		TranslateError:         false,
	})
	if err != nil {
		return nil, fmt.Errorf("db: baglanti kurulamadi: %w", err)
	}
	sqlDB, err := g.DB()
	if err != nil {
		return nil, fmt.Errorf("db: baglanti kurulamadi: %w", err)
	}
	sqlDB.SetMaxOpenConns(max(4, runtime.NumCPU()))
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("db: veritabanina ulasilamadi: %w", err)
	}
	return g, nil
}
