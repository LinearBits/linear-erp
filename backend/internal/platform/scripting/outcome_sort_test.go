package scripting

// GAP-157: scripting exported JSON normalization — the sandbox output must
// have object keys sorted alphabetically at all nesting levels so downstream
// nodes receive a stable payload shape regardless of map iteration order.

import (
	"encoding/json"
	"testing"
)

func TestMarshalSortedKeys_TopLevel(t *testing.T) {
	input := map[string]any{
		"z": 3,
		"a": 1,
		"m": 2,
	}
	b, err := marshalSortedKeys(input)
	if err != nil {
		t.Fatalf("marshalSortedKeys: %v", err)
	}
	// Unmarshal preserving order is not possible in standard library, so we
	// compare the raw JSON bytes for the expected sorted key order.
	got := string(b)
	want := `{"a":1,"m":2,"z":3}`
	if got != want {
		t.Fatalf("sorted keys: got %s, want %s", got, want)
	}
}

func TestMarshalSortedKeys_Nested(t *testing.T) {
	input := map[string]any{
		"outer_z": map[string]any{"b": 2, "a": 1},
		"outer_a": "value",
	}
	b, err := marshalSortedKeys(input)
	if err != nil {
		t.Fatalf("marshalSortedKeys: %v", err)
	}
	// Verify we can round-trip and the top-level keys are sorted.
	var roundTrip map[string]any
	if err := json.Unmarshal(b, &roundTrip); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	// Just verify the raw encoding begins with the lexicographically first key.
	if string(b[:11]) != `{"outer_a":` {
		t.Fatalf("expected outer_a first, got: %s", string(b))
	}
}

func TestMarshalSortedKeys_Array(t *testing.T) {
	input := []any{
		map[string]any{"z": 1, "a": 2},
		"simple",
	}
	b, err := marshalSortedKeys(input)
	if err != nil {
		t.Fatalf("marshalSortedKeys: %v", err)
	}
	got := string(b)
	// First element must have sorted keys.
	if got != `[{"a":2,"z":1},"simple"]` {
		t.Fatalf("array with nested map: got %s, want [{\"a\":2,\"z\":1},\"simple\"]", got)
	}
}

func TestNormalizeExport_NilInput(t *testing.T) {
	out, err := normalizeExport(nil)
	if err != nil {
		t.Fatalf("normalizeExport(nil): %v", err)
	}
	if out != nil {
		t.Fatalf("expected nil output, got %v", out)
	}
}
