package types

import (
	"encoding/json"
	"testing"
)

func TestJSONHasContent(t *testing.T) {
	tests := []struct {
		name string
		raw  json.RawMessage
		want bool
	}{
		{"nil", nil, false},
		{"empty", json.RawMessage{}, false},
		{"null", json.RawMessage("null"), false},
		{"empty object", json.RawMessage("{}"), false},
		{"empty array", json.RawMessage("[]"), false},
		{"whitespace object", json.RawMessage(" {} "), false},
		{"has data", json.RawMessage(`{"theme":"dark"}`), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := JSONHasContent(tc.raw); got != tc.want {
				t.Fatalf("JSONHasContent(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestUserPreferencesApplyToUser_SkipsEmptyJSON(t *testing.T) {
	user := &User{
		ThemePreferences: json.RawMessage(`{"theme":"dark"}`),
	}
	prefs := &UserPreferences{
		ThemePreferences: json.RawMessage(`{}`),
		LayoutSettings:   json.RawMessage(`{"sidebar_collapsed":true}`),
	}
	prefs.ApplyToUser(user)

	if string(user.ThemePreferences) != `{"theme":"dark"}` {
		t.Fatalf("theme should be preserved, got %s", user.ThemePreferences)
	}
	if string(user.LayoutSettings) != `{"sidebar_collapsed":true}` {
		t.Fatalf("layout should be applied, got %s", user.LayoutSettings)
	}
}
