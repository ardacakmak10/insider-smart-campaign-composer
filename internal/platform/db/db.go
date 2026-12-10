// Package db, GORM baglantisini ve migration calistiriciyi saglar.
package db

import (
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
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

// OpenPool eski pgx havuzudur; plan 20 Task 6'da silinir.
func OpenPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("db: havuz kurulamadi: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: veritabanina ulasilamadi: %w", err)
	}
	return pool, nil
}
