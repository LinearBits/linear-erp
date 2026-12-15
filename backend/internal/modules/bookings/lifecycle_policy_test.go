package bookings_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteCannotUnconfirmAppointment(t *testing.T) {
	confirmed := map[string]any{"status": "confirmed"}
	if err := entitypolicy.PrepareGenericUpdate("Appointment", confirmed, map[string]any{"status": "completed"}); err != nil {
		t.Fatalf("completing a confirmed appointment: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Appointment", confirmed, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected returning a confirmed appointment to draft to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Appointment", confirmed, map[string]any{"status": "scheduled"}); err == nil {
		t.Fatal("expected returning a confirmed appointment to scheduled to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Appointment", map[string]any{"status": "scheduled"}, map[string]any{"status": "confirmed"}); err == nil {
		t.Fatal("expected a generic confirm to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Appointment", map[string]any{"status": "draft"}, map[string]any{"status": "completed"}); err != nil {
		t.Fatalf("recording a draft appointment as completed: %v", err)
	}
	if err := entitypolicy.PrepareGenericCreate("Appointment", map[string]any{"status": "confirmed"}); err == nil {
		t.Fatal("expected a generic create as confirmed to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("Appointment", map[string]any{"status": "scheduled"}); err != nil {
		t.Fatalf("creating a scheduled appointment: %v", err)
	}
}
