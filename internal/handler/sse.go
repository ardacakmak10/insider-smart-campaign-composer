package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// defaultHeartbeat bos bekleyen SSE akisina yorum satiri yazma araligidir.
// nginx'in proxy_read_timeout'u (60 sn) ve ara proxy'ler bagimsiz baglantiyi
// kesmesin diye; gercek modelde ilk metinden once uzun bir sessizlik olabilir.
const defaultHeartbeat = 15 * time.Second

// sseWriter text/event-stream cevabidir. Olaylar ve heartbeat ayni mutex ile
// yazilir; her yazimdan sonra flush edilir.
type sseWriter struct {
	mu sync.Mutex
	w  http.ResponseWriter
	rc *http.ResponseController
}

// newSSE basliklari yazar ve akisi acar. X-Accel-Buffering: nginx bu cevabi
// tamponlamaz; olaylar istemciye geldikce gider.
func newSSE(w http.ResponseWriter) *sseWriter {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	s := &sseWriter{w: w, rc: http.NewResponseController(w)}
	_ = s.rc.Flush()
	return s
}

func (s *sseWriter) send(event string, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return s.write(fmt.Sprintf("event: %s\ndata: %s\n\n", event, b))
}

func (s *sseWriter) write(chunk string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.w.Write([]byte(chunk)); err != nil {
		return err
	}
	return s.rc.Flush()
}

// heartbeat ctx bitene kadar her araligda bir yorum satiri yazar. Donen
// fonksiyon goroutine'i durdurur ve bitmesini bekler; handler dondukten sonra
// cevaba yazilmaz.
func (s *sseWriter) heartbeat(ctx context.Context, every time.Duration) (stop func()) {
	if every <= 0 {
		every = defaultHeartbeat
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if s.write(": ping\n\n") != nil {
					return
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}
