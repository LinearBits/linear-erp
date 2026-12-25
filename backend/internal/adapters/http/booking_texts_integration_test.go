//go:build integration

package http_test

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/sms"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
)

const monaPhone = "+201001234567"

// phoneOnly is an appointment whose customer left a phone number and no
// address.
func phoneOnly(start time.Time, more map[string]any) map[string]any {
	out := map[string]any{"invitee_email": "", "invitee_phone": "010 0123 4567", "appointment_start": start.Format(time.RFC3339)}
	for k, v := range more {
		out[k] = v
	}
	return out
}

func TestAppointmentWithOnlyAPhoneIsTexted(t *testing.T) {
	w := bookingsWorld(t, false)
	w.textAccount(false)
	w.setting("bookings", "appointment_texts", "true")
	fitting := w.bookingService("Suit fitting", 45, 1)
	start := w.inDays(3, 10)
	id := w.appointment(phoneOnly(start, map[string]any{"service_id": fitting}))
	booked := "Nile Repairs: Suit fitting is booked for " + dayText(start) + ". Reply STOP to opt out."
	w.wantTexts(monaPhone, booked)
	if n := w.text(`SELECT count(*)::text FROM outbound_emails`); n != "0" {
		t.Fatalf("%s mails queued for a booking without an address", n)
	}

	// A note on it is no news.
	w.must(http.MethodPut, "/entities/Appointment/"+id, map[string]any{"description": "Brings two suits"})
	w.wantTexts(monaPhone, booked)

	moved := w.inDays(4, 15)
	w.must(http.MethodPut, "/entities/Appointment/"+id, map[string]any{"appointment_start": moved.Format(time.RFC3339), "appointment_end": nil})
	changed := "Nile Repairs: Suit fitting is now on " + dayText(moved) + ". Reply STOP to opt out."
	w.wantTexts(monaPhone, booked, changed)

	// One reminder, a day before the new time and none for the old.
	w.now = start.Add(-23 * time.Hour)
	w.wantTexts(monaPhone, booked, changed)
	w.now = moved.Add(-23 * time.Hour)
	reminder := "Nile Repairs: Reminder: Suit fitting on " + dayText(moved) + ". Reply STOP to opt out."
	w.wantTexts(monaPhone, booked, changed, reminder)
	w.wantTexts(monaPhone, booked, changed, reminder)

	w.call("cancelBooking", map[string]any{"id": id, "reason": "Never pays"})
	cancelled := "Nile Repairs: Suit fitting on " + dayText(moved) + " is cancelled. Reply STOP to opt out."
	w.wantTexts(monaPhone, booked, changed, reminder, cancelled)
	for _, body := range w.texted(monaPhone) {
		if !sms.FitsOne(body) || strings.Contains(body, "Never pays") {
			t.Fatalf("text = %q", body)
		}
	}

	got := w.call("listAppointmentMessages", map[string]any{"id": id})
	texts := got["texts"].([]any)
	if got["on"] != false || got["texts_on"] != true || got["text_to"] != monaPhone || len(texts) != 5 {
		t.Fatalf("messages = %v", got)
	}
	sent := 0
	for _, row := range texts {
		if row.(map[string]any)["status"] == textqueue.StatusSent {
			sent++
		}
	}
	if sent != 4 {
		t.Fatalf("%d texts shown as sent, want 4 and the old reminder cancelled: %v", sent, texts)
	}
}

func TestAppointmentTextsAreOffUntilSwitchedOn(t *testing.T) {
	w := bookingsWorld(t, false)
	w.textAccount(false)
	start := w.inDays(3, 10)
	id := w.appointment(phoneOnly(start, nil))
	w.wantTexts(monaPhone)
	if n := w.text(`SELECT count(*)::text FROM outbound_texts`); n != "0" {
		t.Fatalf("%s texts queued while they are off", n)
	}
	if got := w.call("listAppointmentMessages", map[string]any{"id": id}); got["texts_on"] != false {
		t.Fatalf("messages = %v", got)
	}
	// Switched on, then off again before the worker ran: nothing leaves.
	w.setting("bookings", "appointment_texts", "true")
	w.appointment(phoneOnly(w.inDays(4, 10), nil))
	w.exec(`UPDATE system_settings SET setting_value = 'false'::jsonb WHERE tenant_id = $1 AND setting_key = 'appointment_texts'`, w.tenantID)
	w.wantTexts(monaPhone)
}

func TestAppointmentTextsNeedTheCompanysOwnAccount(t *testing.T) {
	w := bookingsWorld(t, false)
	w.setting("bookings", "appointment_texts", "true")
	id := w.appointment(phoneOnly(w.inDays(3, 10), nil))
	if n := w.text(`SELECT count(*)::text FROM outbound_texts`); n != "0" || w.twilio.Calls() != 0 {
		t.Fatalf("%s texts queued without a text account", n)
	}
	if got := w.call("listAppointmentMessages", map[string]any{"id": id}); got["texts_on"] != false {
		t.Fatalf("messages = %v", got)
	}
}

func TestAStoppedNumberGetsNoAppointmentText(t *testing.T) {
	w := bookingsWorld(t, false)
	w.textAccount(false)
	w.setting("bookings", "appointment_texts", "true")
	if err := w.deps.CompanyText.Stop(w.scope(itCommsUserID), monaPhone, companytext.StopByReply); err != nil {
		t.Fatal(err)
	}
	id := w.appointment(phoneOnly(w.inDays(3, 10), nil))
	w.wantTexts(monaPhone)
	got := w.call("listAppointmentMessages", map[string]any{"id": id})
	refused := false
	for _, row := range got["texts"].([]any) {
		if text := row.(map[string]any); text["kind"] == "appointment_confirmation" {
			refused = text["status"] == textqueue.StatusFailed && text["error"] == sms.ReasonStopped
		}
	}
	if !refused || w.twilio.Calls() != 1 {
		t.Fatalf("texts = %v after %d calls to Twilio", got["texts"], w.twilio.Calls())
	}

	// They text START: the next message reaches them.
	if err := w.deps.CompanyText.Start(w.scope(itCommsUserID), monaPhone); err != nil {
		t.Fatal(err)
	}
	later := w.inDays(5, 11)
	w.appointment(phoneOnly(later, nil))
	w.wantTexts(monaPhone, "Nile Repairs: Appointment is booked for "+dayText(later)+". Reply STOP to opt out.")
}

func TestAppointmentTextGoesToTheNumberOnTheBookingOnly(t *testing.T) {
	w := bookingsWorld(t, true)
	w.textAccount(false)
	w.setting("bookings", "appointment_texts", "true")
	start := w.inDays(3, 10)

	// Email and text both go when both are known.
	id := w.appointment(map[string]any{"invitee_phone": "010 0123 4567", "appointment_start": start.Format(time.RFC3339)})
	booked := "Nile Repairs: Appointment is booked for " + dayText(start) + ". Reply STOP to opt out."
	w.wantTexts(monaPhone, booked)
	w.wantMails("mona@example.com", "Your appointment on "+dayText(start))

	// A corrected number is told once, and the address is not told again.
	w.must(http.MethodPut, "/entities/Appointment/"+id, map[string]any{"invitee_phone": "+20 100 765 4321", "contact_phone": "+20 100 765 4321"})
	w.wantTexts("+201007654321", booked)
	w.wantTexts(monaPhone, booked)
	w.wantMails("mona@example.com", "Your appointment on "+dayText(start))

	// A number nobody can dial is shown as such and never handed to Twilio.
	calls := w.twilio.Calls()
	short := w.appointment(map[string]any{"invitee_email": "", "invitee_phone": "12345", "appointment_start": w.inDays(6, 9).Format(time.RFC3339)})
	w.deliver()
	got := w.call("listAppointmentMessages", map[string]any{"id": short})
	texts := got["texts"].([]any)
	if len(texts) != 1 || texts[0].(map[string]any)["error"] != textqueue.ReasonBadNumber || w.twilio.Calls() != calls {
		t.Fatalf("texts = %v", texts)
	}
}

func TestReservationTextsFollowTheTable(t *testing.T) {
	w := bookingsWorld(t, false)
	w.textAccount(false)
	w.setting("bookings", "reservation_texts", "true")
	at := w.inDays(2, 20)
	body := map[string]any{"name": "Salma", "contact_phone": "010 0123 4567", "party_size": 4, "reservation_time": at.Format(time.RFC3339), "status": "pending"}
	id := w.must(http.MethodPost, "/entities/Reservation", body)["id"].(string)
	w.wantTexts(monaPhone)
	w.call("confirmReservation", map[string]any{"id": id})
	booked := "Nile Repairs: Table for 4 is booked for " + dayText(at) + ". Reply STOP to opt out."
	w.wantTexts(monaPhone, booked)
	w.call("cancelReservation", map[string]any{"id": id})
	w.wantTexts(monaPhone, booked, "Nile Repairs: Table for 4 on "+dayText(at)+" is cancelled. Reply STOP to opt out.")
	got := w.call("listReservationMessages", map[string]any{"id": id})
	if got["texts_on"] != true || got["text_to"] != monaPhone || len(got["texts"].([]any)) < 2 {
		t.Fatalf("messages = %v", got)
	}
}

// A guest who books online is texted the link that changes the booking, and
// the text is not kept once it left: the link in it is a key.
func TestOnlineBookingIsTextedItsLink(t *testing.T) {
	w := bookingsWorld(t, false)
	w.textAccount(false)
	w.setting("bookings", "appointment_texts", "true")
	p := w.openPage(1)
	start := w.inDays(3, 9)
	body := guest(p, start, "nour@example.com")
	body["phone"] = "010 0123 4567"
	code, booked, raw := w.visit("10.2.0.1", http.MethodPost, "/booking-pages/"+p.link, body)
	if code != http.StatusOK || booked["texted"] != true || booked["emailed"] == true {
		t.Fatalf("booked: %d %s", code, raw)
	}
	texts := w.texted(monaPhone)
	link := "https://shop.example.com/erp/book/manage#" + booked["token"].(string)
	if len(texts) != 1 || !strings.HasPrefix(texts[0], "Nile Repairs: ") || !strings.HasSuffix(texts[0], " Change: "+link) || strings.Contains(texts[0], "Nour") {
		t.Fatalf("texts = %q, want the link %s", texts, link)
	}
	if kept := w.text(`SELECT string_agg(body, '') FROM outbound_texts WHERE tenant_id = $1 AND status = 'sent'`, w.tenantID); kept != "" {
		t.Fatalf("a sent text keeps its link: %q", kept)
	}

	// A stranger cannot have one number texted without end.
	for i := range 2 * textqueue.MaxToOneNumberADay {
		again := guest(p, w.inDays(4+i, 9), uuid.NewString()[:8]+"@example.com")
		again["phone"] = "010 0123 4567"
		w.visit("10.2.1."+strconv.Itoa(i), http.MethodPost, "/booking-pages/"+p.link, again)
	}
	if n := len(w.texted(monaPhone)); n > textqueue.MaxToOneNumberADay {
		t.Fatalf("one number was texted %d times in a day", n)
	}
}
