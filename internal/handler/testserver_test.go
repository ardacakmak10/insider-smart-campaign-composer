package handler_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/handler"
)

var (
	serversMu sync.Mutex
	servers   = map[*fiber.App]string{}
)

// startServer app'i 127.0.0.1'de gercek bir dinleyiciyle calistirir ve taban
// URL'ini doner. Ayni app icin ikinci cagri ayni sunucuyu doner; test bitince
// sunucu kapanir.
func startServer(t *testing.T, app *fiber.App) string {
	t.Helper()
	serversMu.Lock()
	defer serversMu.Unlock()
	if base, ok := servers[app]; ok {
		return base
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() { _ = app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
	base := "http://" + ln.Addr().String()
	servers[app] = base
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = app.ShutdownWithContext(ctx)
		serversMu.Lock()
		delete(servers, app)
		serversMu.Unlock()
	})
	return base
}

// testClient yonlendirmeleri izlemez ve cookie saklamaz: testler cevabi
// oldugu gibi gorur.
var testClient = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// do req'i (httptest.NewRequest ile kurulmus) app'in gercek sunucusuna
// gonderir ve cevabin tamamini bir kaydediciye kopyalar.
func do(t *testing.T, app *fiber.App, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	out, err := http.NewRequestWithContext(req.Context(), req.Method, startServer(t, app)+req.URL.RequestURI(), req.Body)
	require.NoError(t, err)
	out.Header = req.Header.Clone()
	out.ContentLength = req.ContentLength
	res, err := testClient.Do(out)
	require.NoError(t, err)
	defer res.Body.Close()
	rec := httptest.NewRecorder()
	maps.Copy(rec.Header(), res.Header)
	rec.WriteHeader(res.StatusCode)
	_, err = io.Copy(rec, res.Body)
	require.NoError(t, err)
	return rec
}

// serviceError, WriteServiceError'in err icin yazdigi cevaptir.
func serviceError(t *testing.T, log *slog.Logger, err error) *httptest.ResponseRecorder {
	t.Helper()
	app := fiber.New()
	app.Get("/x", func(c fiber.Ctx) error { return handler.WriteServiceError(c, log, err) })
	return do(t, app, httptest.NewRequest(http.MethodGet, "/x", nil))
}

// syncBuffer, akis goroutine'inin yazdigi loglari testin guvenle okumasi icindir.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
