package functions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

func findInfraEvent(t *testing.T, logs string, event string) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(logs), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(line), &payload); err != nil {
			continue
		}
		if payload["event"] == event {
			return payload
		}
	}
	t.Fatalf("expected event %q in logs, got: %s", event, logs)
	return nil
}

func TestDispatch_CanceledErrorLogsAtInfo(t *testing.T) {
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	r := NewRegistry()
	r.RegisterFunc("cancelMe", func(ctx context.Context, payload json.RawMessage) (any, error) {
		return nil, context.Canceled
	})

	_, err := r.Dispatch(context.Background(), "cancelMe", json.RawMessage(`{}`))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	payload := findInfraEvent(t, buf.String(), "function.dispatch.canceled")
	if got, _ := payload["severity"].(string); got != "info" {
		t.Fatalf("expected severity=info, got %q (%v)", got, payload)
	}
}

func TestDispatch_BadRequestLogsAtWarn(t *testing.T) {
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	r := NewRegistry()
	r.RegisterFunc("badRequest", func(ctx context.Context, payload json.RawMessage) (any, error) {
		return nil, apperr.BadRequest("invalid filter")
	})

	_, _ = r.Dispatch(context.Background(), "badRequest", json.RawMessage(`{}`))
	payload := findInfraEvent(t, buf.String(), "function.dispatch.failed")
	if got, _ := payload["severity"].(string); got != "warn" {
		t.Fatalf("expected severity=warn for bad request, got %q (%v)", got, payload)
	}
}

func TestRegistry_RegisterAndDispatch(t *testing.T) {
	reg := NewRegistry()

	reg.RegisterFunc("echo", func(_ context.Context, payload json.RawMessage) (any, error) {
		return map[string]string{"echo": string(payload)}, nil
	})

	result, err := reg.Dispatch(context.Background(), "echo", json.RawMessage(`"hello"`))
	if err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}

	m, ok := result.(map[string]string)
	if !ok || m["echo"] != `"hello"` {
		t.Errorf("Dispatch() = %v, want echo of hello", result)
	}
}

func TestDispatch_PreservesExistingModuleContext(t *testing.T) {
	reg := NewRegistry()
	reg.RegisterFunc("ownedFn", func(ctx context.Context, _ json.RawMessage) (any, error) {
		if got := logging.ModuleFromContext(ctx); got != "sales" {
			t.Fatalf("module context = %q, want sales", got)
		}
		if got := logging.OperationFromContext(ctx); got != "dispatch" {
			t.Fatalf("operation context = %q, want dispatch", got)
		}
		return map[string]bool{"ok": true}, nil
	})

	ctx := logging.WithModule(context.Background(), "sales")
	if _, err := reg.Dispatch(ctx, "ownedFn", json.RawMessage(`{}`)); err != nil {
		t.Fatalf("Dispatch() error = %v", err)
	}
}

func TestRegistry_DispatchNotFound(t *testing.T) {
	reg := NewRegistry()

	_, err := reg.Dispatch(context.Background(), "nonexistent", nil)
	if err == nil {
		t.Error("Dispatch() should return error for unknown function")
	}
}

func TestRegistry_Has(t *testing.T) {
	reg := NewRegistry()
	reg.RegisterFunc("test", func(_ context.Context, _ json.RawMessage) (any, error) {
		return nil, nil
	})

	if !reg.Has("test") {
		t.Error("Has(test) = false, want true")
	}
	if reg.Has("other") {
		t.Error("Has(other) = true, want false")
	}
}

func TestRegistry_Names(t *testing.T) {
	reg := NewRegistry()
	reg.RegisterFunc("a", func(_ context.Context, _ json.RawMessage) (any, error) { return nil, nil })
	reg.RegisterFunc("b", func(_ context.Context, _ json.RawMessage) (any, error) { return nil, nil })

	names := reg.Names()
	if len(names) != 2 {
		t.Errorf("Names() len = %d, want 2", len(names))
	}
}

// TestRegistry_DuplicateIsNoOp verifies that registering the same function name
// twice does NOT panic (Bug 17 fix), keeps the original handler, and records the
// collision so startup can fail-fast.
func TestRegistry_DuplicateIsNoOp(t *testing.T) {
	reg := NewRegistry()
	reg.RegisterFunc("dup", func(_ context.Context, _ json.RawMessage) (any, error) {
		return "original", nil
	})
	// Second registration must not panic; the first handler is retained.
	reg.RegisterFunc("dup", func(_ context.Context, _ json.RawMessage) (any, error) {
		return "overwrite", nil
	})
	result, err := reg.Dispatch(context.Background(), "dup", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Dispatch() unexpected error: %v", err)
	}
	if result != "original" {
		t.Errorf("Dispatch() = %v; want original handler to be retained", result)
	}
	if got := reg.Collisions(); len(got) != 1 || got[0] != "dup" {
		t.Errorf("Collisions() = %v; want [dup]", got)
	}
}

// TestAssertNoFunctionRPCCollisions verifies the startup fail-fast assertion.
func TestAssertNoFunctionRPCCollisions(t *testing.T) {
	reg := NewRegistry()
	reg.RegisterFunc("a", func(_ context.Context, _ json.RawMessage) (any, error) { return nil, nil })
	if err := AssertNoFunctionRPCCollisions(reg); err != nil {
		t.Fatalf("AssertNoFunctionRPCCollisions() with no dups = %v; want nil", err)
	}

	// Register a duplicate; the assertion must now fail and name the function.
	reg.RegisterFunc("a", func(_ context.Context, _ json.RawMessage) (any, error) { return nil, nil })
	err := AssertNoFunctionRPCCollisions(reg)
	if err == nil {
		t.Fatal("AssertNoFunctionRPCCollisions() with a dup = nil; want error")
	}
	if !strings.Contains(err.Error(), "a") {
		t.Errorf("error %q should name the colliding function", err.Error())
	}
}

// TestDispatch_NotFoundIs404 verifies the not-found sentinel is matchable via
// errors.Is and maps to HTTP 404.
func TestDispatch_NotFoundIs404(t *testing.T) {
	reg := NewRegistry()
	_, err := reg.Dispatch(context.Background(), "nope", nil)
	if err == nil {
		t.Fatal("Dispatch() should return error for unknown function")
	}
	if !errors.Is(err, ErrFunctionNotFound) {
		t.Errorf("err should match ErrFunctionNotFound via errors.Is; got %v", err)
	}
	if got := apperr.HTTPStatus(err); got != 404 {
		t.Errorf("HTTPStatus() = %d; want 404", got)
	}
}

func BenchmarkDispatch(b *testing.B) {
	reg := NewRegistry()
	reg.RegisterFunc("noop", func(_ context.Context, _ json.RawMessage) (any, error) {
		return nil, nil
	})
	ctx := context.Background()
	payload := json.RawMessage(`{}`)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = reg.Dispatch(ctx, "noop", payload)
	}
}

func TestRegistry_ReadOnly(t *testing.T) {
	reg := NewRegistry()
	noop := func(_ context.Context, _ json.RawMessage) (any, error) { return nil, nil }
	reg.RegisterFunc("getThing", noop, WithPermission("thing", "view"), WithReadOnly())
	reg.RegisterFunc("listThings", noop, WithReadOnly(), WithAllowAll())
	reg.RegisterFunc("updateThing", noop, WithPermission("thing", "edit"))
	// A dropped duplicate registration must not change the original's flag.
	reg.RegisterFunc("updateThing", noop, WithReadOnly())

	tests := []struct {
		name string
		want bool
	}{
		{"getThing", true},
		{"listThings", true},
		{"updateThing", false},
		{"missing", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reg.IsReadOnly(tt.name); got != tt.want {
				t.Errorf("IsReadOnly(%q) = %v; want %v", tt.name, got, tt.want)
			}
		})
	}
	if got := reg.ReadOnlyNames(); strings.Join(got, ",") != "getThing,listThings" {
		t.Errorf("ReadOnlyNames() = %v; want [getThing listThings]", got)
	}
	if p, _ := reg.GetPermission("getThing"); p.Resource != "thing" || p.Action != "view" {
		t.Errorf("WithReadOnly must not clobber the permission, got %+v", p)
	}
	if p, _ := reg.GetPermission("listThings"); !p.AllowAll {
		t.Errorf("WithReadOnly must compose with WithAllowAll, got %+v", p)
	}
}

// What a rule answers while somebody only looks is a preview: it is not kept
// as a decision about the record.
func TestDispatch_AReadOnlyFunctionOnlyAsksARule(t *testing.T) {
	reg := NewRegistry()
	decides := func(ctx context.Context, _ json.RawMessage) (any, error) {
		_, decides := runner.SubjectOf(ctx)
		return decides, nil
	}
	reg.RegisterFunc("previewThing", decides, WithReadOnly())
	reg.RegisterFunc("updateThing", decides)
	for name, want := range map[string]bool{"previewThing": false, "updateThing": true} {
		if got, err := reg.Dispatch(t.Context(), name, nil); err != nil || got != want {
			t.Errorf("%s decides = %v, %v; want %v", name, got, err, want)
		}
	}
}
