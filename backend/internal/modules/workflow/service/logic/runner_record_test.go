package logic

import (
	"context"
	"testing"
)

func TestMarshalLogicExecutionField(t *testing.T) {
	raw := marshalLogicExecutionField(context.Background(), "input", map[string]any{"ok": true})
	if string(raw) != `{"ok":true}` {
		t.Fatalf("marshalLogicExecutionField = %s", raw)
	}
	broken := marshalLogicExecutionField(context.Background(), "output", func() {})
	if string(broken) != `{}` {
		t.Fatalf("marshalLogicExecutionField fallback = %s", broken)
	}
}
