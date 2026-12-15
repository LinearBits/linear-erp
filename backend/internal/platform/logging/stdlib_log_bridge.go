package logging

import (
	"log/slog"
	"strings"
	"time"
)

// stdlibLogBridge routes stdlib log output through slog with severity inferred from
// common message prefixes (log.Fatal, log.Printf("WARN ..."), etc.).
type stdlibLogBridge struct {
	handler slog.Handler
}

func newStdlibLogBridge(handler slog.Handler) *stdlibLogBridge {
	return &stdlibLogBridge{handler: handler}
}

func (w *stdlibLogBridge) Write(p []byte) (n int, err error) {
	msg := strings.TrimSpace(string(p))
	if msg == "" {
		return len(p), nil
	}
	level := inferStdlibLogLevel(msg)
	ctx := stdlibLogContext()
	record := slog.NewRecord(time.Now(), level, msg, 0)
	if handleErr := w.handler.Handle(ctx, record); handleErr != nil {
		return len(p), handleErr
	}
	return len(p), nil
}

func inferStdlibLogLevel(msg string) slog.Level {
	upper := strings.ToUpper(msg)
	switch {
	case strings.HasPrefix(upper, "FATAL"),
		strings.HasPrefix(upper, "PANIC"),
		strings.Contains(upper, ": FATAL"),
		strings.Contains(upper, "FATAL:"):
		return slog.LevelError
	case strings.HasPrefix(upper, "ERROR"),
		strings.HasPrefix(upper, "ERR "),
		strings.Contains(upper, ": ERROR"),
		strings.Contains(upper, "ERROR:"):
		return slog.LevelError
	case strings.HasPrefix(upper, "WARN"),
		strings.HasPrefix(upper, "WARNING"),
		strings.Contains(upper, ": WARN"),
		strings.Contains(upper, "WARNING:"):
		return slog.LevelWarn
	case strings.HasPrefix(upper, "DEBUG"):
		return slog.LevelDebug
	default:
		return slog.LevelInfo
	}
}
