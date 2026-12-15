package service

import (
	"context"
	"testing"
	"time"
)

// Closing a resolved case keeps how it was resolved and adds the closing note
// after it; closing an open case makes the note its resolution.
func TestCloseSupportCaseKeepsResolution(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stored map[string]any
		note   string
		want   string
	}{
		{"resolved", map[string]any{"subject": "Refund", "status": "resolved", "resolution": "Refunded to card"}, "Customer confirmed", "Refunded to card\n\nCustomer confirmed"},
		{"resolved no note", map[string]any{"subject": "Refund", "status": "resolved", "resolution": "Refunded to card"}, "", "Refunded to card"},
		{"open", map[string]any{"subject": "Refund", "status": "open"}, "Duplicate of CASE-000007", "Duplicate of CASE-000007"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := dispatchCase(t, tc.stored, "closeSupportCase", map[string]any{"resolution": tc.note})
			if err != nil {
				t.Fatalf("close: %v", err)
			}
			if m["status"] != "closed" || m["resolution"] != tc.want {
				t.Fatalf("closed case = %#v, want resolution %q", m, tc.want)
			}
		})
	}
}

// opened_at never falls after the time the case was logged, so a create or
// an edit cannot restart its service clocks.
func TestOpenedAtNotAfterLogged(t *testing.T) {
	logged := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	data := map[string]any{"created_at": logged, "opened_at": "2026-12-02T09:00:00Z"}
	if err := OpenedAtBeforeCreate(context.Background(), data); err != nil {
		t.Fatal(err)
	}
	if data["opened_at"] != "2026-12-01T09:00:00Z" {
		t.Fatalf("future opened_at = %v", data["opened_at"])
	}
	earlier := map[string]any{"created_at": logged, "opened_at": "2026-12-01T08:00:00Z"}
	if err := OpenedAtBeforeUpdate(context.Background(), "c-1", earlier); err != nil {
		t.Fatal(err)
	}
	if earlier["opened_at"] != "2026-12-01T08:00:00Z" {
		t.Fatalf("earlier opened_at = %v", earlier["opened_at"])
	}
}
