package service

import (
	"encoding/json"
	"testing"
)

func TestParseJSONObj(t *testing.T) {
	raw := map[string]any{"a": 1}
	if got := parseJSONObj(raw); got["a"] != 1 {
		t.Fatalf("map: %v", got)
	}
	if got := parseJSONObj(`{"b":2}`); got["b"] != float64(2) {
		t.Fatalf("string: %v", got)
	}
	if got := parseJSONObj(json.RawMessage(`{"c":3}`)); got["c"] != float64(3) {
		t.Fatalf("raw message: %v", got)
	}
	if parseJSONObj("not-json") != nil {
		t.Fatal("expected nil for invalid json")
	}
}
