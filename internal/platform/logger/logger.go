// Package logger, uygulamanin JSON logger'ini kurar. Kisisel veri loglanmadan
// once domain.MaskPhone / domain.MaskEmail ile maskelenir (DECISIONS D23).
package logger

import (
	"io"
	"log/slog"
)

func New(w io.Writer, level slog.Level) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level}))
}
