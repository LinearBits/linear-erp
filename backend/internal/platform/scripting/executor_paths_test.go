package scripting_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"
)

func TestJSExecutor_PanicRecovery(t *testing.T) {
	exec := scripting.NewJSExecutor()
	_, err := exec.Run(context.Background(), `throw new Error("boom");`, map[string]any{})
	if err == nil {
		t.Fatal("expected error from thrown script")
	}
	if err.Error() == "" {
		t.Fatal("expected non-empty panic error message")
	}
}

func TestJSExecutor_OutputCapture(t *testing.T) {
	exec := scripting.NewJSExecutor()
	out, err := exec.Run(context.Background(), `return { label: "done", total: json.amount * 2 };`, map[string]any{"amount": 21})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m, ok := out.(map[string]any)
	if !ok {
		t.Fatalf("expected map output, got %T", out)
	}
	if m["label"] != "done" {
		t.Fatalf("label=%v", m["label"])
	}
	if m["total"] != float64(42) {
		t.Fatalf("total=%v want 42", m["total"])
	}
}
