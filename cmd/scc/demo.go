package main

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

const (
	defaultWithdrawCount = 6
	maxWithdrawCount     = 100
)

var errDemoUsage = errors.New("hatali demo kullanimi")

type withdrawArgs struct {
	campaignID int64
	count      int
}

// parseDemo "demo withdraw-consent <kampanya-id> [sayi]" argumanlarini okur.
func parseDemo(args []string) (withdrawArgs, error) {
	if len(args) < 3 || len(args) > 4 || args[1] != "withdraw-consent" {
		return withdrawArgs{}, errDemoUsage
	}
	id, err := strconv.ParseInt(args[2], 10, 64)
	if err != nil || id < 1 {
		return withdrawArgs{}, errDemoUsage
	}
	out := withdrawArgs{campaignID: id, count: defaultWithdrawCount}
	if len(args) == 4 {
		n, err := strconv.Atoi(args[3])
		if err != nil || n < 1 || n > maxWithdrawCount {
			return withdrawArgs{}, errDemoUsage
		}
		out.count = n
	}
	return out, nil
}

// runDemo gonderim surerken bazi alicilarin iznini kaldirir: worker bu
// satirlari skipped_no_consent yapar (bolum 10.1, D43).
func runDemo(ctx context.Context, cfg config.Config, log *slog.Logger, a withdrawArgs) error {
	openCtx, cancel := context.WithTimeout(ctx, dbOpenTimeout)
	pool, err := db.OpenPool(openCtx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := repository.NewDemoStore(pool).WithdrawConsent(ctx, a.campaignID, a.count, clock.System{}.Now())
	if err != nil {
		return err
	}
	log.Info("demo: izin geri cekildi", "campaign_id", a.campaignID, "customers", n,
		"at", clock.System{}.Now().Format(time.RFC3339))
	return nil
}
