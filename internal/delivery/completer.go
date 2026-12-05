package delivery

import (
	"context"
	"log/slog"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

// RunCompleter bekleyen ya da yolda satiri kalmayan sending ve paused
// kampanyalari periyodik olarak completed yapar (D65) (bolum 10 "Bitis"). Kosullu UPDATE oldugu icin birden fazla
// worker'da calismasi zararsizdir.
func RunCompleter(ctx context.Context, store repository.DeliveryStore, clk clock.Clock, every time.Duration, log *slog.Logger) {
	if every <= 0 {
		every = 2 * time.Second
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		ids, err := store.CompleteFinished(ctx, clk.Now())
		if err != nil {
			if ctx.Err() == nil {
				log.Error("bitis kontrolu basarisiz", "error", err)
			}
			continue
		}
		for _, id := range ids {
			log.Info("kampanya tamamlandi", "campaign_id", id)
		}
	}
}
