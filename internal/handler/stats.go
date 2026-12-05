package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// defaultStatsInterval canli ozetin gonderilme araligidir.
const defaultStatsInterval = time.Second

// stats kampanyanin dashboard ozetini yazar (bolum 8).
func (a campaignAPI) stats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	st, err := a.statsSvc.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}

// statsStream ozeti SSE ile yayinlar: ilk olay tam ozettir (D24), sonra her
// aralikta yenisi gelir. Sayilar artik degismeyecekse DB sorgulanmaz; akis
// istemci gidene kadar yalnizca heartbeat ile acik kalir.
func (a campaignAPI) statsStream(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	st, err := a.statsSvc.Get(ctx, id)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	sse := newSSE(w)
	stop := sse.heartbeat(ctx, a.heartbeat)
	defer stop()
	every := a.statsEvery
	if every <= 0 {
		every = defaultStatsInterval
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if sse.send("stats", st) != nil {
			return
		}
		if settled(st) {
			t.Stop()
		}
		select {
		case <-ctx.Done():
			return
		case <-a.shutdown:
			return
		case <-t.C:
		}
		if st, err = a.statsSvc.Get(ctx, id); err != nil {
			if !errors.Is(err, context.Canceled) {
				// Akis kapanir; EventSource yeniden baglanir.
				a.log.Error("canli ozet okunamadi", "campaign_id", id, "err", err)
			}
			return
		}
	}
}

// settled ozetin artik degismeyecegini soyler: gonderim bitti (ya da hic baslamayacak) ve durdurulmus
// kampanyada da yolda mesaj kalmadi (D22).
func settled(st domain.CampaignStats) bool {
	switch st.Status {
	case domain.StatusSending, domain.StatusScheduled, domain.StatusPaused:
		// Zamanlanmis ve duraklatilmis kampanya da izlenir: durum degisince sayfa gorur.
		return false
	case domain.StatusStopped:
		return st.InFlight == 0
	}
	return true
}
