//go:build integration

package http_test

import (
	"net/http"
	"sync"
	"testing"
	"time"
)

// atOnce sends the same entity body from several people at the same moment and
// returns how many were kept. The others must be refused, not fail.
func (w *commsWorld) atOnce(entity string, body map[string]any) int {
	w.t.Helper()
	var wg sync.WaitGroup
	codes, answers := make([]int, 5), make([]string, 5)
	for i := range codes {
		wg.Go(func() {
			rec := w.send(http.MethodPost, "/entities/"+entity, body)
			codes[i], answers[i] = rec.Code, rec.Body.String()
		})
	}
	wg.Wait()
	kept := 0
	for i, code := range codes {
		switch {
		case code < 300:
			kept++
		case code >= 500:
			w.t.Fatalf("%s: %d %s", entity, code, answers[i])
		}
	}
	return kept
}

// Staff who book the same person, or the same service with nobody named, for the
// same time at the same moment get one appointment between them.
func TestStaffCannotBookOneAppointmentTimeTwiceAtOnce(t *testing.T) {
	w := bookingsWorld(t, false)
	service, staff := w.bookingService("Haircut", 30, 1), w.employee("Omar")
	for name, body := range map[string]map[string]any{
		"one person":              {"staff_id": staff},
		"one person, a service":   {"staff_id": staff, "service_id": service},
		"a service, nobody named": {"service_id": service},
	} {
		for hour := range 4 {
			start := w.inDays(3+len(name), 9+hour)
			body["name"], body["appointment_start"], body["appointment_end"] = "Fitting", start.Format(time.RFC3339), start.Add(30*time.Minute).Format(time.RFC3339)
			if kept := w.atOnce("Appointment", body); kept != 1 {
				t.Fatalf("%s: %d appointments at one time", name, kept)
			}
		}
	}
}

func TestReservation_OneTableIsNotGivenTwiceAtOnce(t *testing.T) {
	w := newTableWorld(t, "company")
	for hour := range 5 {
		if kept := w.atOnce("Reservation", w.booking(2, w.at(6, 10+2*hour, 0))); kept != 1 {
			t.Fatalf("%d parties at one table", kept)
		}
	}
}
