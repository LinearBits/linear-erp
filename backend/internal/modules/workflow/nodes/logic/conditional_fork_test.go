package logic_test

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicnodes "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
)

func run(t *testing.T, inputs map[string]any) nodes.NodeResult {
	t.Helper()
	res, err := logicnodes.ConditionalForkNode{}.Execute(nodes.NodeContext{
		Ctx:    context.Background(),
		Inputs: inputs,
	})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	return res
}

func TestConditionalFork_boolTrue(t *testing.T) {
	res := run(t, map[string]any{"condition": true, "value": "branch-a"})
	if res.Outputs["true"] != "branch-a" {
		t.Fatalf("true output=%v", res.Outputs)
	}
	if _, hasFalse := res.Outputs["false"]; hasFalse {
		t.Fatal("false output should be absent")
	}
}

func TestConditionalFork_boolFalse(t *testing.T) {
	res := run(t, map[string]any{"condition": false, "value": "branch-b"})
	if res.Outputs["false"] != "branch-b" {
		t.Fatalf("false output=%v", res.Outputs)
	}
	if _, hasTrue := res.Outputs["true"]; hasTrue {
		t.Fatal("true output should be absent")
	}
}

// String coercion: CEL/template expressions emit strings, not Go bools.
func TestConditionalFork_stringTrue(t *testing.T) {
	res := run(t, map[string]any{"condition": "true", "value": "ok"})
	if res.Error != "" {
		t.Fatalf("string 'true' should be coerced, got error: %s", res.Error)
	}
	if res.Outputs["true"] != "ok" {
		t.Fatalf("expected true branch, got %v", res.Outputs)
	}
}

func TestConditionalFork_stringFalse(t *testing.T) {
	res := run(t, map[string]any{"condition": "false", "value": "ok"})
	if res.Error != "" {
		t.Fatalf("string 'false' should be coerced: %s", res.Error)
	}
	if res.Outputs["false"] != "ok" {
		t.Fatalf("expected false branch, got %v", res.Outputs)
	}
}

// Numeric coercion: 1 → true, 0 → false.
func TestConditionalFork_numericCoercion(t *testing.T) {
	res := run(t, map[string]any{"condition": float64(1), "value": "num"})
	if res.Outputs["true"] != "num" {
		t.Fatalf("float64(1) should coerce to true, got %v", res.Outputs)
	}

	res = run(t, map[string]any{"condition": float64(0), "value": "zero"})
	if res.Outputs["false"] != "zero" {
		t.Fatalf("float64(0) should coerce to false, got %v", res.Outputs)
	}
}

func TestConditionalFork_missingCondition(t *testing.T) {
	res := run(t, map[string]any{"value": "x"})
	if res.Error == "" {
		t.Fatal("expected error when condition is missing")
	}
}

func TestConditionalFork_nilCondition(t *testing.T) {
	res := run(t, map[string]any{"condition": nil, "value": "x"})
	if res.Error == "" {
		t.Fatal("expected error when condition is nil")
	}
}

func TestConditionalFork_missingValue(t *testing.T) {
	res := run(t, map[string]any{"condition": true})
	if res.Error == "" {
		t.Fatal("expected error when value is missing")
	}
}
