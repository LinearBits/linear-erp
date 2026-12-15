package types

import "testing"

func TestToSessionResponsePreservesSessionNumber(t *testing.T) {
	response := ToSessionResponse(map[string]any{
		"id":             "session-1",
		"register_id":    "register-1",
		"cashier_id":     "cashier-1",
		"session_number": "SES-0001",
		"status":         "closed",
	})

	if response == nil {
		t.Fatal("expected a session response")
	}
	if response.SessionNumber != "SES-0001" {
		t.Fatalf("expected session number SES-0001, got %q", response.SessionNumber)
	}
}
