package logging

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
)

var panicReporter struct {
	sync.RWMutex
	fn func(context.Context, any, map[string]string)
}

// ConfigurePanicReporter connects generic worker recovery to an external error tracker.
// Passing nil disables the hook. The returned function restores the previous reporter.
func ConfigurePanicReporter(fn func(context.Context, any, map[string]string)) func() {
	panicReporter.Lock()
	previous := panicReporter.fn
	panicReporter.fn = fn
	panicReporter.Unlock()

	return func() {
		panicReporter.Lock()
		panicReporter.fn = previous
		panicReporter.Unlock()
	}
}

// Recover recovers from a panic in the current goroutine and logs it with a
// truncated stack trace as a fatal infra event. Long-lived worker goroutines
// must use this so a single panic does not crash the whole process.
//
// Use it as the deferred call (so recover() runs directly in the deferred fn):
//
//	go func() {
//	    defer logging.Recover(ctx, "workflow.logic_process_worker")
//	    // ...
//	}()
//
// For worker loops, defer it inside a per-item closure so one bad item does not
// terminate the loop.
func Recover(ctx context.Context, name string) {
	if p := recover(); p != nil {
		LogPanic(ctx, name, p)
	}
}

// LogPanic logs an already-recovered panic value with a truncated stack trace.
// Use this when the caller needs to run extra logic on panic (e.g. bump a
// failure counter) and therefore calls recover() itself:
//
//	defer func() {
//	    if r := recover(); r != nil {
//	        metrics.Failed.Add(1)
//	        logging.LogPanic(ctx, "name", r)
//	    }
//	}()
func LogPanic(ctx context.Context, name string, p any) {
	stack := string(debug.Stack())
	if len(stack) > 8*1024 {
		stack = stack[:8*1024] + "...[truncated]"
	}

	InfraEvent(
		ctx, slog.LevelError, "server.process.panic_recovered",
		slog.String("goroutine", name),
		slog.String("event_id", EventID("server.process.panic_recovered", name)),
		slog.String(FieldErrorKind, string(ErrorKindFatal)),
		slog.Any("panic", p),
		slog.String("stack", stack),
	)

	panicReporter.RLock()
	report := panicReporter.fn
	panicReporter.RUnlock()
	if report != nil {
		report(ctx, p, map[string]string{
			"event":     "server.process.panic_recovered",
			"event_id":  EventID("server.process.panic_recovered", name),
			"goroutine": name,
		})
	}
}
