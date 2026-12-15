package outbox

import "testing"

func TestExtractEntityIDFromPayload(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		json string
		want string
	}{
		{"empty", "", ""},
		{"entity_id", `{"entity_id":"e-1"}`, "e-1"},
		{"entityId", `{"entityId":"e-2"}`, "e-2"},
		{"id_fallback", `{"id":"e-3"}`, "e-3"},
		{"invalid", `{`, ""},
		{"blank", `{"entity_id":"  "}`, ""},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := extractEntityIDFromPayload([]byte(tc.json))
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
