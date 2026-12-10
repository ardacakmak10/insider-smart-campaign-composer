package service

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
)

// ReadinessChecker, servisin istek almaya hazir olup olmadigini soyler (/readyz).
type ReadinessChecker interface {
	Ready(ctx context.Context) error
}

type dbReadiness struct {
	db      *gorm.DB
	timeout time.Duration
}

// NewDBReadiness, DB'ye ulasilabildigini ve semanin bu binary ile birebir ayni
// surumde oldugunu kontrol eder. Kontrol timeout'u asarsa hata doner; boylece
// /readyz DB asili kaldiginda da cevap verir.
func NewDBReadiness(g *gorm.DB, timeout time.Duration) ReadinessChecker {
	return &dbReadiness{db: g, timeout: timeout}
}

func (r *dbReadiness) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	sqlDB, err := r.db.DB()
	if err != nil {
		return fmt.Errorf("db'ye ulasilamiyor: %w", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("db'ye ulasilamiyor: %w", err)
	}
	current, latest, dirty, err := db.MigrationStatus(ctx, r.db)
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
