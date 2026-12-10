package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
)

// defaultHeartbeat bos bekleyen SSE akisina yorum satiri yazma araligidir.
// nginx'in proxy_read_timeout'u (60 sn) ve ara proxy'ler bagimsiz baglantiyi
// kesmesin diye; gercek modelde ilk metinden once uzun bir sessizlik olabilir.
const defaultHeartbeat = 15 * time.Second

// sseWriter text/event-stream cevabidir. Olaylar ve heartbeat ayni mutex ile
// yazilir; her yazimdan sonra flush edilir. Ilk yazma hatasi (istemci gitti)
// akisin context'ini iptal eder.
type sseWriter struct {
	mu     sync.Mutex
	w      *bufio.Writer
	cancel context.CancelFunc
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
	_, err := s.w.WriteString(chunk)
	if err == nil {
		err = s.w.Flush()
	}
	if err != nil {
		s.cancel()
	}
	return err
}

// heartbeat ctx bitene kadar her araligda bir yorum satiri yazar. Donen
// fonksiyon goroutine'i durdurur ve bitmesini bekler; akis bittikten sonra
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

// streamSSE basliklari yazar ve run'i Fiber'in akis yazicisinda calistirir.
// X-Accel-Buffering: nginx bu cevabi tamponlamaz; olaylar istemciye geldikce
// gider. Akis handler dondukten sonra yazilir: istegin context'i artik
// kullanilamaz, run kendi context'ini alir; istemci gidince (yazma hatasi) ya
// da run donunce iptal edilir. Akistaki panik loglanir ve akis kapanir; hata
// govdesi eklenmez ve surec dusmez.
func streamSSE(c fiber.Ctx, log *slog.Logger, heartbeat time.Duration, run func(ctx context.Context, s *sseWriter)) error {
	// base handler'dan sonra da gecerlidir: istege degil kapanisa baglidir
	// (shutdownContext); fiber.Ctx ise handler donunce yeniden kullanilir.
	base := c.Context()
	c.Set(fiber.HeaderContentType, "text/event-stream")
	c.Set(fiber.HeaderCacheControl, "no-cache")
	c.Set("X-Accel-Buffering", "no")
	path, requestID := c.Path(), RequestIDFrom(c)
	return c.SendStreamWriter(func(w *bufio.Writer) {
		// Kapanis satiri: istemci gidince ya da kapanista akisin gercekten
		// bittigi buradan gorulur (yol kisisel veri tasimaz, D47).
		defer log.Info("sse akisi kapandi", "path", path, "request_id", requestID)
		ctx, cancel := context.WithCancel(base)
		defer cancel()
		s := &sseWriter{w: w, cancel: cancel}
		defer func() {
			if p := recover(); p != nil {
				log.Error("panic", "panic", fmt.Sprint(p), "path", path, "request_id", requestID,
					"stack", string(debug.Stack()))
			}
		}()
		// fasthttp basliklari ilk govde parcasiyla gonderir; bos flush yetmez.
		// Bir yorum satiri istemciye akisin acildigini hemen gosterir (SSE
		// istemcileri yorumlari atlar).
		if s.write(": open\n\n") != nil {
			return
		}
		stop := s.heartbeat(ctx, heartbeat)
		defer stop()
		run(ctx, s)
	})
}
