package logging

import (
	"context"
	"log/slog"
)

// sourceLevelHandler keeps source metadata only at or above minLevel.
type sourceLevelHandler struct {
	inner    slog.Handler
	minLevel slog.Level
}

func NewSourceLevelHandler(inner slog.Handler, minLevel slog.Level) slog.Handler {
	return &sourceLevelHandler{inner: inner, minLevel: minLevel}
}

func (h *sourceLevelHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *sourceLevelHandler) Handle(ctx context.Context, record slog.Record) error {
	if record.Level < h.minLevel {
		record.PC = 0
	}
	return h.inner.Handle(ctx, record)
}

func (h *sourceLevelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &sourceLevelHandler{inner: h.inner.WithAttrs(attrs), minLevel: h.minLevel}
}

func (h *sourceLevelHandler) WithGroup(name string) slog.Handler {
	return &sourceLevelHandler{inner: h.inner.WithGroup(name), minLevel: h.minLevel}
}
