package handler

import (
	"context"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
)

// ClientIP, clientIP'yi dis test paketine acar.
var ClientIP = clientIP

// WriteServiceError, writeServiceError'i dis test paketine acar.
var WriteServiceError = writeServiceError

// StreamSSE, streamSSE'yi olay gonderen bir fonksiyonla dis test paketine acar.
func StreamSSE(c fiber.Ctx, log *slog.Logger, run func(send func(event string, data any) error)) error {
	return streamSSE(c, log, time.Hour, func(_ context.Context, s *sseWriter) { run(s.send) })
}
