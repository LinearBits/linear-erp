package logging

import (
	"context"
	"log/slog"
)

// fanoutHandler forwards each record to all underlying handlers.
type fanoutHandler struct {
	handlers []slog.Handler
}

func NewFanoutHandler(handlers ...slog.Handler) slog.Handler {
	filtered := make([]slog.Handler, 0, len(handlers))
	for _, h := range handlers {
		if h != nil {
			filtered = append(filtered, h)
		}
	}
	if len(filtered) == 1 {
		return filtered[0]
	}
	return &fanoutHandler{handlers: filtered}
}

func (h *fanoutHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, next := range h.handlers {
		if next.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (h *fanoutHandler) Handle(ctx context.Context, record slog.Record) error {
	var firstErr error
	for _, next := range h.handlers {
		if !next.Enabled(ctx, record.Level) {
			continue
		}
		if err := next.Handle(ctx, record.Clone()); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (h *fanoutHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	nextHandlers := make([]slog.Handler, 0, len(h.handlers))
	for _, next := range h.handlers {
		nextHandlers = append(nextHandlers, next.WithAttrs(attrs))
	}
	return &fanoutHandler{handlers: nextHandlers}
}

func (h *fanoutHandler) WithGroup(name string) slog.Handler {
	nextHandlers := make([]slog.Handler, 0, len(h.handlers))
	for _, next := range h.handlers {
		nextHandlers = append(nextHandlers, next.WithGroup(name))
	}
	return &fanoutHandler{handlers: nextHandlers}
}

// sanitizingHandler applies logging.sanitizeAttr to each attribute before emit.
type sanitizingHandler struct {
	inner    slog.Handler
	truncate bool
}

func NewUntruncatedSanitizingHandler(inner slog.Handler) slog.Handler {
	return NewSanitizingHandlerWithTrimming(inner, false)
}

func NewSanitizingHandlerWithTrimming(inner slog.Handler, truncate bool) slog.Handler {
	if inner == nil {
		return nil
	}
	return &sanitizingHandler{inner: inner, truncate: truncate}
}

func (h *sanitizingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *sanitizingHandler) Handle(ctx context.Context, record slog.Record) error {
	// The message is free text too (stdlib bridge lines, formatted errors):
	// it is masked like an attribute value before it reaches an exporter.
	sanitized := slog.NewRecord(record.Time, record.Level, sanitizeStringValue(record.Message, h.truncate), record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		var clean slog.Attr
		if h.truncate {
			clean = sanitizeAttr(attr)
		} else {
			clean = sanitizeAttrNoTrim(attr)
		}
		if clean.Key != "" {
			sanitized.AddAttrs(clean)
		}
		return true
	})
	return h.inner.Handle(ctx, sanitized)
}

func (h *sanitizingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clean := make([]slog.Attr, 0, len(attrs))
	for _, attr := range attrs {
		var s slog.Attr
		if h.truncate {
			s = sanitizeAttr(attr)
		} else {
			s = sanitizeAttrNoTrim(attr)
		}
		if s.Key != "" {
			clean = append(clean, s)
		}
	}
	return &sanitizingHandler{inner: h.inner.WithAttrs(clean), truncate: h.truncate}
}

func (h *sanitizingHandler) WithGroup(name string) slog.Handler {
	return &sanitizingHandler{inner: h.inner.WithGroup(name), truncate: h.truncate}
}
