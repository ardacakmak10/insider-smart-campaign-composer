// Package db, Postgres baglanti havuzunu ve migration calistiriciyi saglar.
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open, havuzu kurar ve veritabanina gercekten ulasilabildigini ping ile dogrular.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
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
