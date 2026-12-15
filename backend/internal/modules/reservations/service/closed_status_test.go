package service

import "testing"

// A completed, cancelled or no-show reservation is final for a plain save.
func TestClosedReservationKeepsItsStatus(t *testing.T) {
	for _, stored := range []string{"completed", "cancelled", "no_show"} {
		for _, next := range []string{"pending", "draft", "scheduled", "completed", "confirmed", "cancelled", "no_show"} {
			err := refuseGenericReservationStatus(map[string]any{"status": next}, map[string]any{"status": stored})
			if next == stored && err != nil {
				t.Errorf("%s -> %s (unchanged) refused: %v", stored, next, err)
			}
			if next != stored && err == nil {
				t.Errorf("a %s reservation was moved to %s by a plain save", stored, next)
			}
		}
		if err := refuseGenericReservationStatus(map[string]any{"notes": "x"}, map[string]any{"status": stored}); err != nil {
			t.Errorf("a save without a status on a %s reservation: %v", stored, err)
		}
	}
	for _, move := range [][2]string{{"pending", "scheduled"}, {"scheduled", "completed"}, {"confirmed", "completed"}} {
		if err := refuseGenericReservationStatus(map[string]any{"status": move[1]}, map[string]any{"status": move[0]}); err != nil {
			t.Errorf("%s -> %s refused: %v", move[0], move[1], err)
		}
	}
}
