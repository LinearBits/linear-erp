package entitypolicy

import (
	"encoding/json"
	"testing"

	"github.com/shopspring/decimal"
)

func TestSameFieldValueIsExactButKeepsEchoForms(t *testing.T) {
	cases := []struct {
		name string
		a, b any
		same bool
	}{
		{"null and blank", nil, "  ", true},
		{"null and zero", nil, 0.0, false},
		{"number and its text", 50.0, "50.00", true},
		{"number and json.Number", 50.0, json.Number("50.0"), true},
		{"number and decimal", 50.5, decimal.RequireFromString("50.50"), true},
		{"number and int", 3.0, 3, true},
		{"a tiny difference counts", 0.3, 0.30000000001, false},
		{"two texts are text", "001", "1", false},
		{"text ids", "1e3", "1000", false},
		{"bool and its text", true, "true", true},
		{"bool and another text", true, "1", false},
		{"timestamps a minute apart on one day", "2026-09-01T10:00:00Z", "2026-09-01T10:01:00Z", false},
		{"timestamp echoed by a browser", "2026-09-01T10:00:00.123456+00:00", "2026-09-01T10:00:00.123Z", true},
		{"document and its text", []any{map[string]any{"qty": 2.0}}, `[{"qty": 2}]`, true},
		{"document and raw JSON", map[string]any{"a": 1.0}, json.RawMessage(`{"a":1}`), true},
		{"typed lines", []any{map[string]any{"qty": 2.0, "sku": "A"}}, []map[string]any{{"qty": 2, "sku": "A"}}, true},
		{"line number echoed as text", []any{map[string]any{"qty": 2.0}}, []any{map[string]any{"qty": "2"}}, true},
		{"documents that print alike", map[string]any{"a": "1 b:2"}, map[string]any{"a": "1", "b": "2"}, false},
		{"lists that print alike", []any{"a b"}, []any{"a", "b"}, false},
		{"document gains a key", map[string]any{"a": 1.0}, map[string]any{"a": 1.0, "b": nil}, false},
		{"raw null and null", json.RawMessage("null"), nil, true},
	}
	for _, c := range cases {
		if got := sameFieldValue(c.a, c.b); got != c.same {
			t.Errorf("%s: sameFieldValue(%#v, %#v) = %v, want %v", c.name, c.a, c.b, got, c.same)
		}
		if got := sameFieldValue(c.b, c.a); got != c.same {
			t.Errorf("%s (swapped): = %v, want %v", c.name, got, c.same)
		}
	}
}
