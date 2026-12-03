package service

import (
	"context"
	"fmt"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
)

// ReadinessChecker, servisin istek almaya hazir olup olmadigini soyler (/readyz).
type ReadinessChecker interface {
	Ready(ctx context.Context) error
}

type dbReadiness struct {
	pool    *pgxpool.Pool
	src     fs.FS
	timeout time.Duration
}

// NewDBReadiness, DB'ye ulasilabildigini ve semanin bu binary ile birebir ayni
// surumde oldugunu kontrol eder. Kontrol timeout'u asarsa hata doner; boylece
// /readyz DB asili kaldiginda da cevap verir.
func NewDBReadiness(pool *pgxpool.Pool, src fs.FS, timeout time.Duration) ReadinessChecker {
	return &dbReadiness{pool: pool, src: src, timeout: timeout}
}

func (r *dbReadiness) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	if err := r.pool.Ping(ctx); err != nil {
		return fmt.Errorf("db'ye ulasilamiyor: %w", err)
	}
	current, latest, dirty, err := db.MigrationStatus(ctx, r.pool, r.src)
	if err != nil {
		return err
	}
	if dirty {
		return fmt.Errorf("migration %d yarim kalmis (dirty)", current)
	}
	// Tam esitlik: DB geride de ileride de olsa sema bu binary ile uyumsuzdur.
	if current != latest {
		return fmt.Errorf("migration surumu uyumsuz: db=%d, binary=%d", current, latest)
	}
	return nil
}
