package reservations_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteCannotUnconfirmReservation(t *testing.T) {
	confirmed := map[string]any{"status": "confirmed"}
	if err := entitypolicy.PrepareGenericUpdate("Reservation", confirmed, map[string]any{"status": "completed"}); err != nil {
		t.Fatalf("completing a confirmed reservation: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Reservation", confirmed, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected returning a confirmed reservation to draft to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Reservation", confirmed, map[string]any{"status": "no_show"}); err == nil {
		t.Fatal("expected a generic no-show to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Reservation", map[string]any{"status": "scheduled"}, map[string]any{"status": "completed"}); err != nil {
		t.Fatalf("recording a scheduled reservation as completed: %v", err)
	}
	if err := entitypolicy.PrepareGenericCreate("Reservation", map[string]any{"status": "confirmed"}); err == nil {
		t.Fatal("expected a generic create as confirmed to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("Reservation", map[string]any{"status": "scheduled"}); err != nil {
		t.Fatalf("creating a scheduled reservation: %v", err)
	}
}
