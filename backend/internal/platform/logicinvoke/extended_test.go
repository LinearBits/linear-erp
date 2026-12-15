package logicinvoke

import (
	"encoding/json"
	"testing"
)

func TestFloatOutput(t *testing.T) {
	if v, ok := FloatOutput(map[string]any{"pct": 12.5}, "pct"); !ok || v != 12.5 {
		t.Fatalf("v=%v ok=%v", v, ok)
	}
	if v, ok := FloatOutput(map[string]any{"pct": json.Number("7")}, "pct"); !ok || v != 7 {
		t.Fatalf("json.Number v=%v ok=%v", v, ok)
	}
	if _, ok := FloatOutput(map[string]any{}, "missing"); ok {
		t.Fatal("expected false")
	}
}

func TestStringOutput(t *testing.T) {
	if v, ok := StringOutput(map[string]any{"approver": "manager"}, "approver"); !ok || v != "manager" {
		t.Fatalf("v=%q ok=%v", v, ok)
	}
	if _, ok := StringOutput(map[string]any{"approver": ""}, "approver"); ok {
		t.Fatal("empty string should not match")
	}
}

func TestBoolOutput(t *testing.T) {
	if v, ok := BoolOutput(map[string]any{"allowed": false}, "allowed"); !ok || v {
		t.Fatalf("v=%v ok=%v", v, ok)
	}
	if _, ok := BoolOutput(map[string]any{"allowed": true}, "missing"); ok {
		t.Fatal("expected false")
	}
}

func TestEvaluateExtended_NoLogic(t *testing.T) {
	out, ok := EvaluateExtended(t.Context(), "nonexistent.logic.key", map[string]any{"x": 1})
	if ok || out != nil {
		t.Fatalf("ok=%v out=%v", ok, out)
	}
}
