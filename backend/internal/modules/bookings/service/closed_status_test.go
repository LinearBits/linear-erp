package service

import "testing"

// A completed, cancelled or no-show appointment is final for a plain save.
func TestClosedAppointmentKeepsItsStatus(t *testing.T) {
	for _, stored := range []string{"completed", "cancelled", "no_show"} {
		for _, next := range []string{"draft", "scheduled", "completed", "confirmed", "cancelled", "no_show"} {
			err := refuseGenericAppointmentStatus(next, stored)
			if next == stored && err != nil {
				t.Errorf("%s -> %s (unchanged) refused: %v", stored, next, err)
			}
			if next != stored && err == nil {
				t.Errorf("a %s appointment was moved to %s by a plain save", stored, next)
			}
		}
		if err := refuseGenericAppointmentStatus("", stored); err != nil {
			t.Errorf("a save without a status on a %s appointment: %v", stored, err)
		}
	}
	// Open appointments keep the plain moves they had.
	for _, move := range [][2]string{{"draft", "scheduled"}, {"scheduled", "completed"}, {"confirmed", "completed"}, {"scheduled", "draft"}} {
		if err := refuseGenericAppointmentStatus(move[1], move[0]); err != nil {
			t.Errorf("%s -> %s refused: %v", move[0], move[1], err)
		}
	}
	if err := refuseGenericAppointmentStatus("cancelled", "scheduled"); err == nil {
		t.Error("cancel must still go through cancelBooking")
	}
}
