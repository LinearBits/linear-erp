package http

import (
	"encoding/json"
	"testing"
)

func TestBoolFromQueryMap(t *testing.T) {
	tests := []struct {
		name string
		m    map[string]any
		key  string
		want bool
	}{
		{"nil map", nil, "include_archived", false},
		{"bool true", map[string]any{"include_archived": true}, "include_archived", true},
		{"bool false", map[string]any{"include_archived": false}, "include_archived", false},
		{"string true", map[string]any{"include_archived": " TRUE "}, "include_archived", true},
		{"string false", map[string]any{"include_archived": "no"}, "include_archived", false},
		{"missing key", map[string]any{"other": 1}, "include_archived", false},
		{"unsupported type", map[string]any{"include_archived": 1}, "include_archived", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := boolFromQueryMap(tc.m, tc.key); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestFlexibleFilters_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantNil bool
		wantLen int
	}{
		{"null", "null", true, 0},
		{"empty array", "[]", false, 0},
		{"object", `{"status":"active"}`, false, 1},
		{"whitespace null", "  null  ", true, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var f flexibleFilters
			if err := json.Unmarshal([]byte(tc.raw), &f); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if tc.wantNil {
				if f != nil {
					t.Fatalf("expected nil filters, got %#v", f)
				}
				return
			}
			if len(f) != tc.wantLen {
				t.Fatalf("len=%d want %d (%#v)", len(f), tc.wantLen, f)
			}
		})
	}
}

func TestIncludeItemsOrDefault(t *testing.T) {
	if !includeItemsOrDefault(nil) {
		t.Fatal("nil should default true")
	}
	falseVal := false
	if includeItemsOrDefault(&falseVal) {
		t.Fatal("explicit false should be honored")
	}
}
