package delivery

import (
	"context"
	"log/slog"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// RunScheduler her aralikta saati gelmis zamanlanmis kampanyalari baslatir (D44).
// Kosullu UPDATE oldugu icin birden fazla worker ayni kampanyayi bir kez baslatir.
func RunScheduler(ctx context.Context, store repository.DeliveryStore, clk clock.Clock, every time.Duration, log *slog.Logger) {
	if every <= 0 {
		every = 5 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		ids, err := store.StartDue(ctx, clk.Now())
		if err != nil {
			if ctx.Err() == nil {
				log.Error("zamanlama kontrolu basarisiz", "error", err)
			}
			continue
		}
		for _, id := range ids {
			log.Info("zamanlanmis kampanya basladi", "campaign_id", id)
		}
	}
}
