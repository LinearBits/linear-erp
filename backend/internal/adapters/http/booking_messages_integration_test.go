//go:build integration

package http_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	bookingsmodule "github.com/LinearBits/linear-erp/internal/modules/bookings"
	reservationsmodule "github.com/LinearBits/linear-erp/internal/modules/reservations"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// bookingsWorld is a company that takes appointments and reservations, with
// every email switch as given.
func bookingsWorld(t *testing.T, emails bool) *commsWorld {
	var w *commsWorld
	w = newCommsWorld(t,
		func(d pluginkit.ServiceDeps) pluginkit.Module {
			d.PluginEnabled = func(context.Context, string, string) (bool, error) { return w == nil || !w.bookingsOff, nil }
			return bookingsmodule.NewModule(d)
		},
		func(d pluginkit.ServiceDeps) pluginkit.Module { return reservationsmodule.NewModule(d) },
	)
	w.exec(`UPDATE companies SET email = 'hello@nile.example.com', timezone = 'Africa/Cairo' WHERE id = $1`, w.companyID)
	if emails {
		w.setting("bookings", "appointment_emails", "true")
		w.setting("bookings", "reservation_emails", "true")
	}
	return w
}

func (w *commsWorld) setting(category, key, value string) {
	w.t.Helper()
	w.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, $4, $5, $6::jsonb)`,
		uuid.NewString(), w.tenantID, w.companyID, category, key, value)
}

func (w *commsWorld) bookingService(name string, minutes, capacity int) string {
	w.t.Helper()
	return w.must(http.MethodPost, "/entities/BookingService", map[string]any{
		"name": name, "duration_minutes": minutes, "capacity": capacity, "price": 20,
	})["id"].(string)
}

func (w *commsWorld) employee(name string) string {
	w.t.Helper()
	id := uuid.NewString()
	w.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status) VALUES ($1, $2, $3, $4, 'active')`,
		id, w.tenantID, w.companyID, name)
	return id
}

// inDays is hour o'clock in Cairo, days from the world's today.
func (w *commsWorld) inDays(days, hour int) time.Time {
	w.t.Helper()
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		w.t.Fatal(err)
	}
	now := w.now.In(cairo)
	return time.Date(now.Year(), now.Month(), now.Day()+days, hour, 0, 0, 0, cairo)
}

func (w *commsWorld) appointment(fields map[string]any) string {
	w.t.Helper()
	body := map[string]any{"name": "Fitting", "invitee_name": "Mona", "invitee_email": "mona@example.com"}
	for k, v := range fields {
		body[k] = v
	}
	return w.must(http.MethodPost, "/entities/Appointment", body)["id"].(string)
}

// mailed returns the subjects sent to address so far.
func (w *commsWorld) mailed(address string) []string {
	w.t.Helper()
	var out []string
	for _, m := range w.box.To(address) {
		out = append(out, m.Subject)
	}
	return out
}

func (w *commsWorld) wantMails(address string, subjects ...string) {
	w.t.Helper()
	w.deliver()
	got := w.mailed(address)
	if strings.Join(got, "\n") != strings.Join(subjects, "\n") {
		w.t.Fatalf("mails to %s:\n%s\nwant\n%s", address, strings.Join(got, "\n"), strings.Join(subjects, "\n"))
	}
}

func dayText(t time.Time) string { return t.Format("Mon 2 Jan, 15:04") }

func TestAppointmentMailsFollowTheBooking(t *testing.T) {
	w := bookingsWorld(t, true)
	fitting := w.bookingService("Suit fitting", 45, 1)
	start := w.inDays(3, 10)
	id := w.appointment(map[string]any{"service_id": fitting, "appointment_start": start.Format(time.RFC3339), "description": "Difficult customer"})
	booked := "Your appointment on " + dayText(start)
	w.wantMails("mona@example.com", booked)
	m := w.box.Sent()[0]
	if m.FromName != "Nile Repairs" || m.ReplyTo != "hello@nile.example.com" || !strings.Contains(m.Text, "Suit fitting") ||
		!strings.Contains(m.Text, "10:00 (Africa/Cairo)") || strings.Contains(m.Text+m.HTML, "Difficult") {
		t.Fatalf("mail = %+v", m)
	}
	if len(m.Attachments) != 1 || !strings.Contains(string(m.Attachments[0].Content), "DTEND:"+start.Add(45*time.Minute).UTC().Format("20060102T150405Z")) {
		t.Fatalf("calendar file = %+v", m.Attachments)
	}

	// Confirming it, a note on it and a repeated save are no news.
	w.call("confirmBooking", map[string]any{"id": id})
	w.must(http.MethodPut, "/entities/Appointment/"+id, map[string]any{"description": "Brings two suits"})
	w.wantMails("mona@example.com", booked)

	moved := w.inDays(4, 15)
	w.must(http.MethodPut, "/entities/Appointment/"+id, map[string]any{"appointment_start": moved.Format(time.RFC3339), "appointment_end": nil})
	changed := "Your appointment is now on " + dayText(moved)
	w.wantMails("mona@example.com", booked, changed)

	// The reminder goes a day before the new time, once, and none for the old.
	w.now = start.Add(-23 * time.Hour)
	w.wantMails("mona@example.com", booked, changed)
	w.now = moved.Add(-23 * time.Hour)
	reminder := "Reminder: your appointment on " + dayText(moved)
	w.wantMails("mona@example.com", booked, changed, reminder)
	w.wantMails("mona@example.com", booked, changed, reminder)

	w.call("cancelBooking", map[string]any{"id": id, "reason": "Never pays"})
	cancelled := "Your appointment on " + dayText(moved) + " is cancelled"
	w.wantMails("mona@example.com", booked, changed, reminder, cancelled)
	last := w.box.Sent()[3]
	if strings.Contains(last.Text+last.HTML, "Never pays") || !strings.Contains(string(last.Attachments[0].Content), "METHOD:CANCEL") {
		t.Fatalf("cancellation = %+v", last)
	}

	got := w.call("listAppointmentMessages", map[string]any{"id": id})
	messages := got["messages"].([]any)
	if got["on"] != true || got["to"] != "mona@example.com" || len(messages) != 5 || messages[0].(map[string]any)["status"] != "sent" {
		t.Fatalf("messages = %v", got)
	}
}

// A company that looks at its online bookings first holds them back as drafts.
// The customer hears its answer, whichever it is.
func TestCustomerHearsWhatBecameOfAHeldBooking(t *testing.T) {
	w := bookingsWorld(t, true)
	held := func(hour int, address string, online bool) (id, day string) {
		start := w.inDays(3, hour)
		id = w.appointment(map[string]any{"appointment_start": start.Format(time.RFC3339), "invitee_email": address})
		w.exec(`UPDATE appointments SET booked_online = $2 WHERE id = $1`, id, online)
		w.must(http.MethodPut, "/entities/Appointment/"+id, map[string]any{"status": "draft"})
		w.wantMails(address)
		return id, dayText(start)
	}
	id, day := held(9, "agreed@example.com", true)
	w.call("confirmBooking", map[string]any{"id": id})
	w.wantMails("agreed@example.com", "Your appointment on "+day)

	id, day = held(11, "declined@example.com", true)
	w.call("cancelBooking", map[string]any{"id": id, "reason": "Fully booked"})
	w.wantMails("declined@example.com", "Your appointment on "+day+" is cancelled")

	// A draft the staff wrote was never shown to its customer.
	id, _ = held(13, "unaware@example.com", false)
	w.call("cancelBooking", map[string]any{"id": id})
	w.wantMails("unaware@example.com")
}

func TestAppointmentMailsAreOffUntilSwitchedOn(t *testing.T) {
	w := bookingsWorld(t, false)
	start := w.inDays(3, 10)
	id := w.appointment(map[string]any{"appointment_start": start.Format(time.RFC3339)})
	w.wantMails("mona@example.com")
	if n := w.text(`SELECT count(*)::text FROM outbound_emails`); n != "0" {
		t.Fatalf("%s mails queued while they are off", n)
	}
	if got := w.call("listAppointmentMessages", map[string]any{"id": id}); got["on"] != false {
		t.Fatalf("messages = %v", got)
	}
	// Switched on, then off again before the worker ran: nothing leaves.
	w.setting("bookings", "appointment_emails", "true")
	w.appointment(map[string]any{"appointment_start": w.inDays(4, 10).Format(time.RFC3339)})
	w.exec(`UPDATE system_settings SET setting_value = 'false'::jsonb WHERE tenant_id = $1 AND setting_key = 'appointment_emails'`, w.tenantID)
	w.wantMails("mona@example.com")
}

func TestAppointmentMailGoesToTheRightAddressOnly(t *testing.T) {
	w := bookingsWorld(t, true)
	start := w.inDays(3, 10)
	id := w.appointment(map[string]any{"appointment_start": start.Format(time.RFC3339), "invitee_email": "wrong@example.com"})
	w.must(http.MethodPut, "/entities/Appointment/"+id, map[string]any{"invitee_email": "right@example.com"})
	w.wantMails("right@example.com", "Your appointment on "+dayText(start))
	w.wantMails("wrong@example.com")

	// The customer record's address stands in; archiving one drops its reminder.
	customer := uuid.NewString()
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email) VALUES ($1, $2, $3, 'Omar', 'omar@example.com')`, customer, w.tenantID, w.companyID)
	kept := w.inDays(3, 12)
	id = w.must(http.MethodPost, "/entities/Appointment", map[string]any{"name": "Repair", "customer_id": customer, "appointment_start": kept.Format(time.RFC3339)})["id"].(string)
	w.wantMails("omar@example.com", "Your appointment on "+dayText(kept))
	w.must(http.MethodPost, "/entities/Appointment/"+id+"/archive", nil)
	w.now = kept.Add(-20 * time.Hour)
	w.wantMails("omar@example.com", "Your appointment on "+dayText(kept))

	// The host's scheduler shares the table and writes its own mail.
	host := uuid.NewString()
	w.exec(`INSERT INTO appointments (id, tenant_id, company_id, booking_origin, status, appointment_start, invitee_email, invitee_name)
		VALUES ($1, $2, $3, 'interview', 'scheduled', $4, 'candidate@example.com', 'Lina')`, host, w.tenantID, w.companyID, w.inDays(5, 9))
	w.sendAs(itCommsUserID, w.companyID, http.MethodPut, "/entities/Appointment/"+host, map[string]any{"appointment_start": w.inDays(6, 9).Format(time.RFC3339)})
	w.wantMails("candidate@example.com")
}

// A booking without an address of its own uses the customer record's, also when
// that was corrected after the reminder was planned.
func TestReminderFollowsTheCustomersCorrectedAddress(t *testing.T) {
	w := bookingsWorld(t, true)
	customer := uuid.NewString()
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, email) VALUES ($1, $2, $3, 'Omar', 'typo@example.com')`, customer, w.tenantID, w.companyID)
	start := w.inDays(5, 12)
	w.must(http.MethodPost, "/entities/Appointment", map[string]any{"name": "Repair", "customer_id": customer, "appointment_start": start.Format(time.RFC3339)})
	w.wantMails("typo@example.com", "Your appointment on "+dayText(start))
	w.exec(`UPDATE customers SET email = 'omar@example.com' WHERE id = $1`, customer)
	w.now = start.Add(-23 * time.Hour)
	for range 2 {
		w.wantMails("omar@example.com", "Reminder: your appointment on "+dayText(start))
	}
	w.wantMails("typo@example.com", "Your appointment on "+dayText(start))
}

func TestReservationMailsFollowTheTable(t *testing.T) {
	w := bookingsWorld(t, true)
	at := w.inDays(2, 20)
	body := map[string]any{"name": "Salma", "contact_email": "salma@example.com", "party_size": 4, "reservation_time": at.Format(time.RFC3339), "status": "pending"}
	id := w.must(http.MethodPost, "/entities/Reservation", body)["id"].(string)
	w.wantMails("salma@example.com")
	w.call("confirmReservation", map[string]any{"id": id})
	booked := "Your reservation on " + dayText(at)
	w.wantMails("salma@example.com", booked)
	if m := w.box.Sent()[0]; !strings.Contains(m.Text, "Table for 4") {
		t.Fatalf("mail = %s", m.Text)
	}
	w.must(http.MethodPut, "/entities/Reservation/"+id, map[string]any{"party_size": 6})
	changed := "Your reservation is now on " + dayText(at)
	w.wantMails("salma@example.com", booked, changed)
	w.now = at.Add(-24 * time.Hour).Add(time.Minute)
	reminder := "Reminder: your reservation on " + dayText(at)
	w.wantMails("salma@example.com", booked, changed, reminder)
	w.call("cancelReservation", map[string]any{"id": id})
	w.wantMails("salma@example.com", booked, changed, reminder, "Your reservation on "+dayText(at)+" is cancelled")
	if got := w.call("listReservationMessages", map[string]any{"id": id}); len(got["messages"].([]any)) < 4 {
		t.Fatalf("messages = %v", got)
	}
}

func TestVisitMailFailureIsShownAndStaysInItsCompany(t *testing.T) {
	w := bookingsWorld(t, true)
	w.box.Fail(func(email.Message) error { return email.Permanent(errors.New("550 no such mailbox")) })
	id := w.appointment(map[string]any{"appointment_start": w.inDays(3, 10).Format(time.RFC3339)})
	w.deliver()
	got := w.call("listAppointmentMessages", map[string]any{"id": id})
	var failed bool
	for _, m := range got["messages"].([]any) {
		if row := m.(map[string]any); row["kind"] == "appointment_confirmation" {
			failed = row["status"] == "failed" && row["error"] != ""
		}
	}
	if !failed {
		t.Fatalf("messages = %v", got)
	}
	other := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(w.ctx, t, w.db, w.tenantID, other, "IT Comms", "Other Shop")
	if rec := w.sendAs(itCommsUserID, other, http.MethodPost, "/functions/listAppointmentMessages", map[string]any{"id": id}); rec.Code != http.StatusNotFound {
		t.Fatalf("another company reads the messages: %d %s", rec.Code, rec.Body)
	}
}
