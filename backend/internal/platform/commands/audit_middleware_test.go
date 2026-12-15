package commands

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
)

type captureAuditWriter struct {
	audit.NullWriter // satisfies the rest of the Writer interface
	entityType       string
	entityID         string
	action           string
	payload          map[string]any
	calls            int
}

func (w *captureAuditWriter) Write(_ context.Context, entityType, entityID, action string, payload map[string]any) {
	w.calls++
	w.entityType = entityType
	w.entityID = entityID
	w.action = action
	w.payload = payload
}

type fakeCmd struct{ name string }

func (c fakeCmd) Name() string                     { return c.name }
func (c fakeCmd) Validate(_ context.Context) error { return nil }

func TestAuditMiddleware_RecordsSuccessAfterHandler(t *testing.T) {
	w := &captureAuditWriter{}
	mw := AuditMiddleware(w)

	called := false
	next := func(_ context.Context, _ Command) (any, error) {
		// Audit must not be written before the handler runs.
		if w.calls != 0 {
			t.Fatal("audit written before handler ran")
		}
		called = true
		return "ok", nil
	}

	res, err := mw(next)(context.Background(), fakeCmd{name: "processSaleTransaction"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res != "ok" {
		t.Fatalf("result not passed through, got %v", res)
	}
	if !called {
		t.Fatal("handler was not invoked")
	}
	if w.calls != 1 {
		t.Fatalf("expected 1 audit write, got %d", w.calls)
	}
	if got := w.payload["status"]; got != "success" {
		t.Fatalf("expected status=success, got %v", got)
	}
	if _, ok := w.payload["error"]; ok {
		t.Fatal("error field should be absent on success")
	}
	if w.action != "execute" || w.entityType != "command" || w.entityID != "processSaleTransaction" {
		t.Fatalf("unexpected audit metadata: %q/%q/%q", w.entityType, w.entityID, w.action)
	}
}

func TestAuditMiddleware_RecordsFailureWithError(t *testing.T) {
	w := &captureAuditWriter{}
	mw := AuditMiddleware(w)

	wantErr := errors.New("boom")
	next := func(_ context.Context, _ Command) (any, error) {
		return nil, wantErr
	}

	res, err := mw(next)(context.Background(), fakeCmd{name: "processVoidTransaction"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("original error not returned, got %v", err)
	}
	if res != nil {
		t.Fatalf("expected nil result on failure, got %v", res)
	}
	if w.calls != 1 {
		t.Fatalf("expected 1 audit write, got %d", w.calls)
	}
	if got := w.payload["status"]; got != "failed" {
		t.Fatalf("expected status=failed, got %v", got)
	}
	if got := w.payload["error"]; got != "boom" {
		t.Fatalf("expected error=boom, got %v", got)
	}
}

type invalidCmd struct{ name string }

func (c invalidCmd) Name() string { return c.name }
func (invalidCmd) Validate(_ context.Context) error {
	return errors.New("validation: missing field")
}

func TestAuditMiddleware_RecordsValidationFailureWithError(t *testing.T) {
	w := &captureAuditWriter{}
	mw := AuditMiddleware(w)

	next := func(_ context.Context, cmd Command) (any, error) {
		if err := cmd.Validate(context.Background()); err != nil {
			return nil, err
		}
		t.Fatal("handler must not run when validation fails")
		return nil, nil
	}

	_, err := mw(next)(context.Background(), invalidCmd{name: "processSaleTransaction"})
	if err == nil {
		t.Fatal("expected validation error")
	}
	if w.calls != 1 {
		t.Fatalf("expected 1 audit write, got %d", w.calls)
	}
	if got := w.payload["status"]; got != "failed" {
		t.Fatalf("expected status=failed, got %v", got)
	}
	if got := w.payload["error"]; got != "validation: missing field" {
		t.Fatalf("expected validation error in audit payload, got %v", got)
	}
}

func TestAuditMiddleware_NilWriterIsNonFatal(t *testing.T) {
	mw := AuditMiddleware(nil)
	next := func(_ context.Context, _ Command) (any, error) { return 42, nil }
	res, err := mw(next)(context.Background(), fakeCmd{name: "adjustRegisterCash"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res != 42 {
		t.Fatalf("result not passed through, got %v", res)
	}
}
