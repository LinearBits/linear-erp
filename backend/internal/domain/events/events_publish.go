package events

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// Publish delivers event to every subscriber. Failures are logged; use the
// outbox (PublishDomainEvent with an OutboxWriter) for retried delivery.
func (b *Bus) Publish(ctx context.Context, event Event) {
	_, _ = b.PublishSkipping(ctx, event, nil)
}

// PublishSkipping delivers event to the subscribers whose names are not in
// delivered (the ones that already handled this event on an earlier attempt)
// and reports whether all of them succeeded, plus the names of the
// subscribers that succeeded in this call, for the caller to record.
func (b *Bus) PublishSkipping(ctx context.Context, event Event, delivered map[string]bool) (ok bool, succeeded []string) {
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}
	event.NormalizeEnvelope()

	b.mu.RLock()
	handlers := b.handlers[event.Type]
	wildcardHandlers := b.handlers["*"]
	timeout := b.effectiveHandlerTimeout()
	unroutableHandler := b.unroutableHandler
	sem := b.handlerSem
	b.mu.RUnlock()

	observability.RecordDomainEvent(string(event.Type))

	logging.DomainEvent(
		ctx, "eventbus.publish",
		slog.String("event_type", string(event.Type)),
		slog.String("tenant_id", event.TenantID),
		slog.String("company_id", event.CompanyID),
		slog.String("entity_id", event.EntityID),
		slog.Int("handler_count", len(handlers)),
		slog.Int("wildcard_handler_count", len(wildcardHandlers)),
	)

	allOK := true
	acquire := func(ctx context.Context) error {
		if sem == nil {
			return nil
		}
		select {
		case sem <- struct{}{}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	release := func() {
		if sem != nil {
			<-sem
		}
	}
	run := func(name string, h Handler, kind string) {
		if delivered[name] {
			return
		}
		if !invokeHandler(ctx, event, kind, name, h, timeout, acquire, release) {
			allOK = false
			return
		}
		succeeded = append(succeeded, name)
	}
	for _, s := range handlers {
		run(s.name, s.handler, "event_handler")
	}
	for _, s := range wildcardHandlers {
		run(s.name, s.handler, "wildcard_handler")
	}
	// GAP-172: route to dead-letter handler when no subscriber claimed the event.
	if len(handlers) == 0 && len(wildcardHandlers) == 0 && unroutableHandler != nil {
		run(unroutableSubscriberName, unroutableHandler, "unroutable_handler")
	}
	return allOK, succeeded
}

// invokeHandler runs a single subscriber synchronously with two safety nets so one
// misbehaving subscriber cannot crash the publisher or block the remaining handlers:
//   - a per-handler timeout context (defaultHandlerTimeout) that ctx-aware handlers honor;
//   - a panic recovery that logs and returns so the loop continues to the next handler.
//
// Returns false when the handler panicked or exceeded the advisory timeout.
//
// The result MUST be a named return assigned inside the deferred function:
// panic and timeout are only observable there, and the outbox dispatcher uses
// this outcome to decide delivered-vs-retry. An unnamed `return !pan && !timedOut`
// would evaluate before the defer runs and report timed-out handlers as OK,
// acking outbox rows whose ctx-aware handlers aborted mid-work.
func invokeHandler(ctx context.Context, event Event, handlerKind, subscriber string, h Handler, timeout time.Duration, acquire func(context.Context) error, release func()) (ok bool) {
	if err := acquire(ctx); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "eventbus.handler.slot_unavailable",
			slog.String("event_type", string(event.Type)),
			slog.String("handler_kind", handlerKind),
			logging.ErrorAttr(err),
		)
		return false
	}
	defer release()

	hctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	started := time.Now()
	var pan bool
	var handlerErr error
	defer func() {
		duration := time.Since(started)
		// Per-handler latency histogram covers both the ok and panic paths so a
		// repeatedly-panicking subscriber is still visible in dashboards.
		observability.RecordEventHandlerDuration(string(event.Type), handlerKind, duration)
		// A handler whose context hit its deadline was cancelled mid-flight: a
		// ctx-aware handler may have aborted with work unfinished. Report failure
		// (timedOut) so the outbox re-delivers rather than acking — and losing —
		// the event. Handlers here are expected to be idempotent, so at-least-once
		// re-delivery is safe; silent event loss is not. A handler that finished
		// *before* the deadline (hctx.Err() == nil) is OK even if it ran close to
		// the limit. This matches the documented contract above and is the
		// behaviour guarded by TestPublishOutcome_TimedOutHandlerReportsFailure.
		//
		// Note: the deferred cancel() from context.WithTimeout is registered before
		// this func, so (LIFO) it has not run yet — hctx.Err() reflects only a real
		// deadline firing, never our own manual cancel.
		timedOut := hctx.Err() == context.DeadlineExceeded
		if timedOut {
			observability.RecordEventHandlerTimeout(string(event.Type), handlerKind)
			logging.InfraEvent(
				hctx, slog.LevelWarn, "eventbus.handler.timed_out",
				slog.String("event_type", string(event.Type)),
				slog.String("handler_kind", handlerKind),
				slog.Int64("duration_ms", duration.Milliseconds()),
				slog.Int64("timeout_ms", timeout.Milliseconds()),
				slog.String("outcome", "timeout"),
			)
		}
		if r := recover(); r != nil {
			pan = true
			recoverEventHandlerPanic(hctx, event, handlerKind, r)
		}
		if handlerErr != nil && !pan && !timedOut {
			logging.InfraEvent(
				hctx, slog.LevelWarn, "eventbus.handler.failed",
				slog.String("event_type", string(event.Type)),
				slog.String("handler_kind", handlerKind),
				slog.String("subscriber", subscriber),
				logging.ErrorAttr(handlerErr),
				slog.String("outcome", "error"),
			)
		}
		if !pan && !timedOut && handlerErr == nil {
			logging.InfraEvent(
				hctx, slog.LevelDebug, "eventbus.handler.finished",
				slog.String("event_type", string(event.Type)),
				slog.String("handler_kind", handlerKind),
				slog.String("outcome", "ok"),
				slog.Int64("duration_ms", duration.Milliseconds()),
			)
		}
		ok = !pan && !timedOut && handlerErr == nil
	}()
	handlerErr = h(hctx, event)
	return true // final value assigned in the deferred function above
}

func recoverEventHandlerPanic(ctx context.Context, event Event, handlerKind string, panicValue any) {
	stack := string(debug.Stack())
	if len(stack) > 8*1024 {
		stack = stack[:8*1024] + "...[truncated]"
	}
	eventID := logging.EventID("eventbus.panic", string(event.Type), handlerKind)
	logging.InfraEvent(
		ctx, slog.LevelError, "eventbus.handler.panic",
		slog.String("event_type", string(event.Type)),
		slog.String("handler_kind", handlerKind),
		slog.String("event_id", eventID),
		slog.String("error_kind", string(logging.ErrorKindFatal)),
		slog.Any("panic", panicValue),
		slog.String("stack", stack),
		slog.String("outcome", "panic"),
	)
	observability.RecordEventHandlerPanic(string(event.Type), handlerKind)
	observability.ReportPanic(ctx, panicValue, map[string]string{
		"event":        "eventbus.handler.panic",
		"event_type":   string(event.Type),
		"handler_kind": handlerKind,
		"event_id":     eventID,
	})
}
