package commands

// GAP-111: command bus idempotent replay audit — when a command with a nil
// Redis client is dispatched (idempotency disabled) the audit middleware must
// still record the result. This guards the composition order: idempotency
// (passthrough) → audit (must still fire).

import (
	"context"
	"errors"
	"testing"
)

type idempotentFakeCmd struct {
	name string
	key  string
}

func (c idempotentFakeCmd) Name() string                     { return c.name }
func (c idempotentFakeCmd) Validate(_ context.Context) error { return nil }
func (c idempotentFakeCmd) IdempotencyKey() string           { return c.key }

// TestIdempotencyMiddleware_NilRedis_Passthrough confirms that a nil Redis
// client causes IdempotencyMiddleware to act as a pure passthrough: the handler
// runs and the idempotency key is ignored.
func TestIdempotencyMiddleware_NilRedis_Passthrough(t *testing.T) {
	mw := IdempotencyMiddleware(nil, "cmd:idem", 0)

	calls := 0
	next := func(_ context.Context, _ Command) (any, error) {
		calls++
		return "result", nil
	}

	res, err := mw(next)(context.Background(), idempotentFakeCmd{name: "saleOrder", key: "uuid-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res != "result" {
		t.Fatalf("result not passed through, got %v", res)
	}
	if calls != 1 {
		t.Fatalf("handler invoked %d times, want 1", calls)
	}
}

// TestIdempotencyAndAudit_Composition verifies that when both IdempotencyMiddleware
// (nil redis = passthrough) and AuditMiddleware are composed in the canonical order,
// the audit writer records the outcome of the dispatched command.
func TestIdempotencyAndAudit_Composition(t *testing.T) {
	w := &captureAuditWriter{}

	idemMW := IdempotencyMiddleware(nil, "cmd:idem", 0)
	auditMW := AuditMiddleware(w)

	handler := func(_ context.Context, _ Command) (any, error) {
		return "sale-ok", nil
	}

	// Wrap: audit wraps idempotency which wraps handler.
	wrapped := auditMW(idemMW(handler))

	res, err := wrapped(context.Background(), idempotentFakeCmd{name: "processSaleTransaction", key: "idem-123"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res != "sale-ok" {
		t.Fatalf("result %v, want sale-ok", res)
	}
	if w.calls != 1 {
		t.Fatalf("audit write count=%d, want 1", w.calls)
	}
	if w.payload["status"] != "success" {
		t.Fatalf("audit status=%v, want success", w.payload["status"])
	}
	if _, hasErr := w.payload["error"]; hasErr {
		t.Fatal("audit should not contain error key on success")
	}
}

// TestIdempotencyAndAudit_Composition_ErrorCase verifies the audit record
// captures a failure when the underlying command returns an error.
func TestIdempotencyAndAudit_Composition_ErrorCase(t *testing.T) {
	w := &captureAuditWriter{}

	idemMW := IdempotencyMiddleware(nil, "cmd:idem", 0)
	auditMW := AuditMiddleware(w)

	wantErr := errors.New("order conflict")
	handler := func(_ context.Context, _ Command) (any, error) {
		return nil, wantErr
	}

	wrapped := auditMW(idemMW(handler))
	_, err := wrapped(context.Background(), idempotentFakeCmd{name: "processSaleTransaction", key: "idem-456"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("got error %v, want %v", err, wantErr)
	}
	if w.calls != 1 {
		t.Fatalf("audit write count=%d, want 1", w.calls)
	}
	if w.payload["status"] != "failed" {
		t.Fatalf("audit status=%v, want failed", w.payload["status"])
	}
}
