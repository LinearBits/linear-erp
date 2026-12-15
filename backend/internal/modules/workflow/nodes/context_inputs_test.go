package nodes

import "testing"

func TestContextFromInputs(t *testing.T) {
	ctx := map[string]any{"id": "c"}
	if got := ContextFromInputs(NodeContext{Inputs: map[string]any{"context": ctx, "input": map[string]any{"id": "i"}}}); got["id"] != "c" {
		t.Fatalf("context = %#v", got)
	}
	if got := ContextFromInputs(NodeContext{Inputs: map[string]any{"payload": map[string]any{"id": "p"}}}); got["id"] != "p" {
		t.Fatalf("payload = %#v", got)
	}
	if got := ContextFromInputs(NodeContext{}); got == nil || len(got) != 0 {
		t.Fatalf("empty = %#v", got)
	}
}
