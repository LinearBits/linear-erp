package events

import "testing"

// A note is a CustomerInteraction to a workflow, and it still says whose note
// it is.
func TestNameRecord(t *testing.T) {
	for name, tc := range map[string]struct {
		own   any
		about any
	}{
		"a note about an employee":       {own: "employee", about: "employee"},
		"a record that names itself":     {own: "customerinteraction"},
		"a record without such a column": {},
		"an empty column":                {own: ""},
	} {
		t.Run(name, func(t *testing.T) {
			payload := map[string]any{"id": "n1"}
			if tc.own != nil {
				payload["entity_type"] = tc.own
			}
			NameRecord(payload, "CustomerInteraction")
			if payload["entity_type"] != "CustomerInteraction" || payload[PayloadAboutType] != tc.about {
				t.Fatalf("payload = %v, want it about %v", payload, tc.about)
			}
			// An event that is published again tells the same.
			NameRecord(payload, "CustomerInteraction")
			if payload[PayloadAboutType] != tc.about {
				t.Fatalf("told twice: %v", payload)
			}
		})
	}
}
