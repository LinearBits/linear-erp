//go:build integration

package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Bookings, tables and support requests follow the company's own rule on every
// route that decides about them, and are as they always were without one.
func TestFlowsBookings(t *testing.T) {
	c := newBookingsFlow(t)
	t.Run("what giving up a booking costs", func(t *testing.T) { c.in(t).cancellationRule() })
	t.Run("a customer who moves a booking online", func(t *testing.T) { c.in(t).onlineMoveUnderTheRule() })
	t.Run("a customer who does not come", func(t *testing.T) { c.in(t).noShowUnderTheRule() })
	t.Run("a workflow that cancels", func(t *testing.T) { c.in(t).workflowCancels() })
	t.Run("how long a table is kept", func(t *testing.T) { c.in(t).seatingRule() })
	t.Run("a deposit for a big party", func(t *testing.T) { c.in(t).depositRule() })
	t.Run("when a request is due", func(t *testing.T) { c.in(t).supportRule() })
	t.Run("who is done", func(t *testing.T) { c.in(t).rulesOnCompleting() })
	t.Run("tickets that are sold and given back", func(t *testing.T) { c.in(t).rulesOnTickets() })
	t.Run("an event that is called off", func(t *testing.T) { c.in(t).cancelledEvent() })
}

type bookingsFlow struct{ *flowCompany }

func newBookingsFlow(t *testing.T) bookingsFlow {
	c := newFlowCompany(t, 1)
	c.must("the chart of accounts", c.do(c.first, "seedChartOfAccounts", map[string]any{}), http.StatusOK)
	c.must("a tax zone", c.create(c.first, "TaxZone", map[string]any{
		"name": "Home", "country_code": "US", "state_code": "CA", "is_default": true,
	}), http.StatusCreated)
	return bookingsFlow{c}
}

func (c bookingsFlow) in(t *testing.T) bookingsFlow { return bookingsFlow{c.flowCompany.in(t)} }

const cancellationKey = "bookings.cancellation_policy"

// lateRule asks half of what a customer gives up less than a day ahead, a fifth
// of a VIP, and nothing for what the company calls off. A booking may not be
// moved or archived for the customer.
var lateRule = rule{
	reads:   []string{"action", "cancelled_by_staff", "hours_before_start", "customer_status"},
	answers: []string{"allowed", "refund_percent", "reason"},
	rows: [][]string{
		{`"move"`, `true`, ``, ``, `false`, `0`, `"ask_the_customer"`},
		{`"archive"`, ``, ``, ``, `false`, `0`, `"booked_work"`},
		{``, `true`, ``, ``, `true`, `100`, `"our_doing"`},
		{``, ``, `< 24`, `"vip"`, `true`, `80`, `"late_vip"`},
		{``, ``, `< 24`, ``, `true`, `50`, `"late_change"`},
		{``, ``, ``, ``, `true`, `100`, `"in_time"`},
	},
}

func (c bookingsFlow) customer(status string) string {
	c.t.Helper()
	return fmt.Sprint(c.must("a customer", c.create(c.first, "Customer", map[string]any{
		"full_name": "Guest " + uuid.NewString()[:8], "status": status,
	}), http.StatusCreated).data["id"])
}

// booking is a scheduled booking of 40 that starts in some hours.
func (c bookingsFlow) booking(customer string, hours int) string {
	c.t.Helper()
	return fmt.Sprint(c.must("a booking", c.create(c.first, "Appointment", map[string]any{
		"name": "Cut " + uuid.NewString()[:8], "customer_id": customer, "price": 40, "status": "scheduled",
		"appointment_start": inHours(hours), "appointment_end": inHours(hours + 1),
	}), http.StatusCreated).data["id"])
}

func inHours(hours int) string {
	return time.Now().UTC().Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
}

// owes is what a booking that was given up asks of its customer.
func (c bookingsFlow) owes(id string) map[string]any {
	c.t.Helper()
	return c.must("what the booking owes", c.do(c.first, "getBookingCancellation", map[string]any{"id": id}), http.StatusOK).data
}

func (c bookingsFlow) wantOwed(what, id string, fee float64, reason string) {
	c.t.Helper()
	got := c.owes(id)
	if got["status"] != "open" || got["keep"] != fee || got["reason"] != reason || got["by_rule"] != true {
		c.t.Fatalf("%s: %v, want a fee of %v for %q", what, got, fee, reason)
	}
}

func (c bookingsFlow) wantNothingOwed(what, id string) {
	c.t.Helper()
	if got := c.owes(id); got["status"] != nil && got["status"] != "" {
		c.t.Fatalf("%s: %v, want nothing", what, got)
	}
}

// wantRefused is a refusal that a visitor reads: it names no rule.
func (c bookingsFlow) wantRefused(what string, got answer, message string) {
	c.t.Helper()
	if got.status != http.StatusUnprocessableEntity || got.message != message || len(got.details) != 0 {
		c.t.Fatalf("%s: answered %d %q, want %q\n%s", what, got.status, got.message, message, got.body)
	}
}

func (c bookingsFlow) archive(entity, id string) answer {
	c.t.Helper()
	return c.ask(http.MethodPost, c.first, "/api/v1/entities/"+entity+"/"+id+"/archive", map[string]any{"reason": "a test"})
}

func (c bookingsFlow) cancellationRule() {
	guest, vip := c.customer("active"), c.customer("vip")
	cancel := func(customer string, hours int, with map[string]any) string {
		c.t.Helper()
		id := c.booking(customer, hours)
		payload := map[string]any{"id": id, "reason": "a test"}
		for field, value := range with {
			payload[field] = value
		}
		c.must("cancel", c.do(c.first, "cancelBooking", payload), http.StatusOK)
		return id
	}
	// without checks what a company with no rule of its own always had.
	without := func(when string) {
		c.t.Helper()
		c.wantNothingOwed("a late cancellation "+when, cancel(guest, 3, nil))
		c.wantNothingOwed("a late cancellation of a VIP "+when, cancel(vip, 3, nil))
		moved := c.booking(guest, 3)
		row := c.must("move a booking "+when, c.edit(c.first, "Appointment", moved, map[string]any{
			"appointment_start": inHours(80), "appointment_end": inHours(81),
		}), http.StatusOK).data
		if raw, _ := row["raw_payload"].(map[string]any); raw["late_move"] != nil || raw["logic_applied"] != nil {
			c.t.Fatalf("a move %s left %v", when, raw)
		}
		c.must("archive a booking "+when, c.archive("Appointment", moved), http.StatusOK)
	}
	without("before the rule")

	c.put(cancellationKey, lateRule)
	c.wantOwed("a late cancellation", cancel(guest, 3, nil), 20, "late change")
	c.wantOwed("a late cancellation of a VIP", cancel(vip, 3, nil), 8, "late vip")
	c.wantNothingOwed("a cancellation in time", cancel(guest, 30, nil))
	c.wantNothingOwed("what the company calls off", cancel(guest, 3, map[string]any{"cancelled_by": "staff"}))
	kept := c.booking(guest, 3)
	for what, move := range map[string]map[string]any{
		"a move the rule refuses":             {"appointment_start": inHours(80), "appointment_end": inHours(81)},
		"a move the rule refuses, to a draft": {"appointment_start": inHours(80), "appointment_end": inHours(81), "status": "draft"},
	} {
		c.refused(what, c.edit(c.first, "Appointment", kept, move), cancellationKey,
			"Your cancellation rule does not allow this booking to be moved (ask the customer).")
	}
	c.must("a note on it", c.edit(c.first, "Appointment", kept, map[string]any{"description": "Bring the file"}), http.StatusOK)
	c.refused("an archive the rule refuses", c.archive("Appointment", kept), cancellationKey,
		"Your cancellation rule does not allow this booking to be archived (booked work).")
	if n := c.count("appointments WHERE id = $1 AND NOT COALESCE(archived, false) AND appointment_start < now() + interval '4 hours'", kept); n != 1 {
		c.t.Fatal("the refused booking was moved or archived")
	}

	c.turnOff(cancellationKey)
	without("after the rule")
}

// visitor asks a public page, as somebody without an account.
func (c bookingsFlow) visitor(method, path string, body any) answer {
	c.t.Helper()
	stranger := *c.flowCompany
	stranger.token, stranger.companyID = "", ""
	return stranger.ask(method, c.first, "/api/v1/public"+path, body)
}

func (c bookingsFlow) onlineMoveUnderTheRule() {
	service := fmt.Sprint(c.must("a service", c.create(c.first, "BookingService", map[string]any{
		"name": "Haircut", "duration_minutes": 30, "capacity": 1, "price": 40,
	}), http.StatusCreated).data["id"])
	staff := uuid.NewString()
	c.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status) VALUES ($1, $2, $3, 'Sami', 'active')`, staff, c.tenantID, c.companyID)
	hours := []map[string]any{}
	for day := range 7 {
		hours = append(hours, map[string]any{"day": day, "from": "00:00", "to": "23:59"})
	}
	link := fmt.Sprint(c.must("open the page", c.do(c.first, "saveBookingPage", map[string]any{
		"open": true, "hours": hours, "staff_ids": []string{staff}, "service_ids": []string{service},
		"slot_minutes": 30, "notice_hours": 0, "days_ahead": 30,
	}), http.StatusOK).data["link"])
	// free is the first time the page offers some hours from now.
	free := func(hours int) string {
		c.t.Helper()
		from := time.Now().UTC().Add(time.Duration(hours) * time.Hour)
		got := c.must("the free times", c.visitor(http.MethodGet, "/booking-pages/"+link+"/times?days=2&service_id="+service+"&from="+from.Format(time.DateOnly), nil), http.StatusOK)
		var out struct {
			Data []struct {
				Times []string `json:"times"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(got.body), &out); err != nil {
			c.t.Fatal(err)
		}
		for _, day := range out.Data {
			for _, at := range day.Times {
				if start, err := time.Parse(time.RFC3339, at); err == nil && start.After(from) {
					return at
				}
			}
		}
		c.t.Fatalf("nothing is free: %s", got.body)
		return ""
	}
	book := func(hours int) (id, token string) {
		c.t.Helper()
		request := map[string]any{
			"service_id": service, "start": free(hours), "name": "Nour", "email": uuid.NewString()[:8] + "@example.com", "request_id": uuid.NewString(),
		}
		token = fmt.Sprint(c.must("book online", c.visitor(http.MethodPost, "/booking-pages/"+link, request), http.StatusOK).data["token"])
		if err := c.pool.QueryRow(c.t.Context(), `SELECT id FROM appointments WHERE manage_token = $1 AND booked_online`, token).Scan(&id); err != nil {
			c.t.Fatal(err)
		}
		return id, token
	}
	visit := func(what, token string, more map[string]any) answer {
		c.t.Helper()
		body := map[string]any{"token": token}
		for field, value := range more {
			body[field] = value
		}
		return c.visitor(http.MethodPost, "/booking-visits/"+what, body)
	}
	moveThenCancel := func() string {
		c.t.Helper()
		id, token := book(2)
		c.must("move it online", visit("move", token, map[string]any{"start": free(80)}), http.StatusOK)
		c.must("cancel it online", visit("cancel", token, nil), http.StatusOK)
		return id
	}
	c.wantNothingOwed("moved and cancelled without a rule", moveThenCancel())

	c.put(cancellationKey, lateRule)
	id := moveThenCancel()
	c.wantOwed("moved late, then cancelled long before the new time", id, 20, "late change")
	if got := c.owes(id); got["late_move"] != true {
		c.t.Fatalf("nothing says that the late move costs it: %v", got)
	}

	c.put(cancellationKey, rule{reads: []string{"action", "cancelled_by_staff"}, answers: []string{"allowed", "reason"}, rows: [][]string{
		{`"move"`, `false`, `false`, `"one_change_only"`}, {``, ``, `true`, ``},
	}})
	_, token := book(2)
	c.wantRefused("a move online the rule refuses", visit("move", token, map[string]any{"start": free(80)}),
		"This booking cannot be moved here (one change only). Please contact us directly.")
	c.turnOff(cancellationKey)
	c.must("the same move after the rule", visit("move", token, map[string]any{"start": free(80)}), http.StatusOK)

	// A rule of the company's own tells a booking made on the page from one
	// made at the desk.
	const key = "record.appointment.create"
	c.put(key, rule{reads: []string{"user.via", "booked_online"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"online"`, `true`, `false`, `"Please call us to book this week."`},
		{`"online"`, ``, `false`, `"The booking does not say that it was made online."`},
	}})
	try := func() answer {
		return c.visitor(http.MethodPost, "/booking-pages/"+link, map[string]any{
			"service_id": service, "start": free(4), "name": "Nour", "email": "nour@example.com", "request_id": uuid.NewString(),
		})
	}
	c.refused("a booking online the rule refuses", try(), key, "Please call us to book this week.")
	c.booking(c.customer("active"), 49)
	// A visitor does not read what the company calls its rule, nor its roles.
	c.put(key, rule{reads: []string{"user.via"}, answers: []string{"require_role"}, rows: [][]string{{`"online"`, `"manager"`}}})
	silent := try()
	c.refused("a booking online that asks for a role", silent, key, "This cannot be done online. Please contact us.")
	if silent.details["rule_title"] != nil {
		c.t.Fatalf("the visitor is told of the rule: %s", silent.body)
	}
	c.booking(c.customer("active"), 50)
	c.turnOff(key)

	// A booking that goes back to a draft is not over: it waits for staff.
	id, token = book(6)
	c.must("set it back to a draft", c.edit(c.first, "Appointment", id, map[string]any{"status": "draft"}), http.StatusOK)
	if got := c.must("see the draft", visit("view", token, nil), http.StatusOK).data; got["status"] != "booked" || got["can_cancel"] != false ||
		got["why"] != "We still have to confirm this booking. Please contact us directly to change it." {
		c.t.Fatalf("the visitor reads %v", got)
	}
	c.must("confirm it", c.do(c.first, "confirmBooking", map[string]any{"id": id}), http.StatusOK)
	if got := c.must("see it confirmed", visit("view", token, nil), http.StatusOK).data; got["status"] != "booked" || got["can_cancel"] != true || got["why"] != nil {
		c.t.Fatalf("the visitor of a confirmed booking reads %v", got)
	}
}

func (c bookingsFlow) noShowUnderTheRule() {
	missed := func(what string) string {
		c.t.Helper()
		id := c.booking(c.customer("active"), 5)
		c.exec(`UPDATE appointments SET appointment_start = now() - interval '2 hours', appointment_end = now() - interval '1 hour' WHERE id = $1`, id)
		c.must(what, c.do(c.first, "markNoShow", map[string]any{"id": id}), http.StatusOK)
		return id
	}
	c.wantNothingOwed("a no-show without a rule", missed("mark a no-show"))
	c.put(cancellationKey, lateRule)
	c.wantNothingOwed("a no-show the rule does not name", missed("mark a no-show"))
	c.put(cancellationKey, rule{reads: []string{"action"}, answers: []string{"allowed", "refund_percent", "reason"}, rows: [][]string{
		{`"no_show"`, `true`, `25`, `"did_not_come"`}, {``, `true`, `100`, `"in_time"`},
	}})
	c.wantOwed("a no-show the rule names", missed("mark a no-show"), 30, "did not come")
	c.turnOff(cancellationKey)
	c.wantNothingOwed("a no-show after the rule", missed("mark a no-show"))
}

// A workflow that cancels does the company's own doing: the customer owes no
// late fee, unless the step says that they called it off.
func (c bookingsFlow) workflowCancels() {
	document := func(event, action string) map[string]any {
		input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
		return map[string]any{
			"name": "Close the day", "trigger": "erp_event", "enabled": true,
			"nodes": []map[string]any{
				{"id": "trigger", "name": "Something happens to a booking", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{
					input("eventName", event), input("entityType", "Appointment"),
				}},
				{"id": "act", "name": "Act on it", "type": "erp-record-action", "x": 420, "y": 160, "inputs": []map[string]any{
					input("entityType", "Appointment"), input("entityId", "{{entity.id}}"), input("action", action), input("reason", "We are closed"),
				}},
			},
			"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "act"}},
		}
	}
	c.put(cancellationKey, lateRule)
	path := c.automation("/workflows")
	id := fmt.Sprint(c.must("save the workflow", c.ask(http.MethodPost, c.first, path, document("entity.created", "cancel_booking")), http.StatusCreated).data["id"])
	publish := func() {
		c.t.Helper()
		c.must("publish the workflow", c.ask(http.MethodPost, c.first, path+"/"+id+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)
	}
	version := func() any {
		c.t.Helper()
		return c.must("read the workflow", c.ask(http.MethodGet, c.first, path+"/"+id, nil), http.StatusOK).data["updatedAt"]
	}
	guest := c.customer("active")
	// cancelled is a booking the workflow called off.
	cancelled := func(what string) string {
		c.t.Helper()
		booking := c.booking(guest, 3)
		c.soon(what, func() bool {
			return c.count("appointments WHERE id = $1 AND status = 'cancelled' AND cancellation_reason = 'We are closed'", booking) == 1
		})
		return booking
	}
	publish()
	c.wantNothingOwed("what a workflow calls off", cancelled("the workflow calls it off"))

	change := func(event, action string) {
		c.t.Helper()
		changed := document(event, action)
		changed["version"] = version()
		c.must("change the workflow", c.ask(http.MethodPut, c.first, path+"/"+id, changed), http.StatusOK)
		publish()
	}
	change("entity.created", "cancel_booking_for_customer")
	c.soon("the changed workflow cancels for the customer", func() bool {
		return c.owes(cancelled("the workflow calls it off"))["keep"] == 20.0
	})

	change("entity.status_changed", "forgive_cancellation")
	c.soon("the changed workflow lets go of what a cancellation costs", func() bool {
		booking := c.booking(guest, 3)
		c.must("cancel", c.do(c.first, "cancelBooking", map[string]any{"id": booking, "reason": "a test"}), http.StatusOK)
		for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			if got := c.owes(booking); got["status"] == "waived" {
				return got["note"] == "We are closed" && got["keep"] == 20.0
			}
		}
		return false
	})

	c.must("turn the workflow off", c.ask(http.MethodPatch, c.first, path+"/"+id+"/enabled",
		map[string]any{"enabled": false, "version": version()}), http.StatusOK)
	c.turnOff(cancellationKey)
}

func (c bookingsFlow) seatingRule() {
	const key = "reservations.seating_policy"
	c.exec(`UPDATE companies SET timezone = 'Asia/Tokyo' WHERE id = $1`, c.companyID)
	defer c.exec(`UPDATE companies SET timezone = NULL WHERE id = $1`, c.companyID)
	table := func(area string) any {
		c.t.Helper()
		return c.must("a table", c.create(c.first, "TableLayout", map[string]any{
			"name": "Table " + uuid.NewString()[:8], "area": area, "seat_capacity": 8, "table_count": 4,
		}), http.StatusCreated).data["id"]
	}
	garden, hall := table("Garden Terrace"), table("Hall")
	// Friday half past eleven in the evening in London is Saturday morning in
	// Tokyo.
	friday := time.Now().UTC().AddDate(0, 0, 14)
	for friday.Weekday() != time.Friday {
		friday = friday.AddDate(0, 0, 1)
	}
	late := time.Date(friday.Year(), friday.Month(), friday.Day(), 23, 30, 0, 0, time.UTC)
	turn := func(at any, when time.Time) any {
		c.t.Helper()
		return c.must("a reservation", c.create(c.first, "Reservation", map[string]any{
			"name": "Mona", "table_layout_id": at, "party_size": 2, "reservation_time": when.Format(time.RFC3339),
		}), http.StatusCreated).data["turn_minutes"]
	}
	if got := turn(garden, late); got != nil {
		c.t.Fatalf("a table is kept %v minutes without a rule", got)
	}

	c.put(key, rule{
		reads:   []string{"area_name", "weekday", "hour"},
		answers: []string{"turn_time_minutes", "no_show_grace_minutes"},
		rows: [][]string{
			{`"Garden Terrace"`, `"saturday"`, `[6..10]`, `45`, `5`},
			{`"Garden Terrace"`, ``, ``, `75`, `5`},
			{``, ``, ``, `100`, `5`},
		},
	})
	for _, want := range []struct {
		what    string
		at      any
		when    time.Time
		minutes float64
	}{
		{"on the terrace on Saturday morning", garden, late, 45},
		{"on the terrace on Saturday evening", garden, late.Add(12 * time.Hour), 75},
		{"in the hall", hall, late, 100},
	} {
		if got := turn(want.at, want.when); got != want.minutes {
			c.t.Fatalf("a table %s is kept %v minutes, want %v", want.what, got, want.minutes)
		}
	}
	c.turnOff(key)
	if got := turn(garden, late); got != nil {
		c.t.Fatalf("a table is kept %v minutes after the rule", got)
	}
}

// depositRule: a deposit that the rule asks for stands between the guest and a
// confirmed table, and stays with its reservation whatever another rule refuses.
func (c bookingsFlow) depositRule() {
	const key, onStatus, onPayment = "reservations.seating_policy", "record.reservation.status", "record.payment.create"
	guest := c.customer("active")
	party := func(size int) string {
		c.t.Helper()
		return fmt.Sprint(c.must("a reservation", c.create(c.first, "Reservation", map[string]any{
			"name": "Mona", "customer_id": guest, "party_size": size, "reservation_time": inHours(5),
		}), http.StatusCreated).data["id"])
	}
	act := func(function, id string, with map[string]any) answer {
		c.t.Helper()
		payload := map[string]any{"id": id}
		if strings.HasSuffix(function, "Deposit") {
			payload["payment_method"], payload["idempotency_key"] = "card", uuid.NewString()
		}
		for field, value := range with {
			payload[field] = value
		}
		return c.do(c.first, function, payload)
	}
	stands := func(what, id, want string, payments int) {
		c.t.Helper()
		got := c.text(`SELECT concat_ws(' ', status, deposit_status, round(deposit_amount, 2)) FROM reservations WHERE id = $1`, id)
		if n := c.count("payments WHERE customer_id = $1", guest); got != want || n != payments {
			c.t.Fatalf("%s: %q with %d payments, want %q with %d", what, got, n, want, payments)
		}
	}
	c.must("confirm a table without a rule", act("confirmReservation", party(8), nil), http.StatusOK)

	c.put(key, rule{
		reads: []string{"party_size"}, answers: []string{"no_show_grace_minutes", "require_deposit", "deposit_per_guest"},
		rows: [][]string{{`>= 6`, `90`, `true`, `10`}, {``, `90`, `false`, `0`}},
	})
	c.must("confirm a small party", act("confirmReservation", party(2), nil), http.StatusOK)
	id := party(8)
	c.refused("a table without its deposit", act("confirmReservation", id, nil), key,
		"A deposit of 80.00 USD is due for this reservation. Take it, or let the guest book without it, then confirm.")
	c.must("take the deposit", act("takeReservationDeposit", id, nil), http.StatusOK)
	c.must("confirm it", act("confirmReservation", id, nil), http.StatusOK)
	stands("a deposit that was paid", id, "confirmed held 80.00", 1)

	no := func(message string) rule {
		return rule{reads: []string{"user.via"}, answers: []string{"allowed", "message"}, rows: [][]string{{``, `false`, `"` + message + `"`}}}
	}
	c.put(onStatus, no("Call the owner first."))
	c.refused("a cancellation", act("cancelReservation", id, map[string]any{"reason": "ill"}), onStatus, "Call the owner first.")
	stands("a cancellation that was refused", id, "confirmed held 80.00", 1)
	c.turnOff(onStatus)
	c.must("cancel it", act("cancelReservation", id, map[string]any{"reason": "ill"}), http.StatusOK)
	c.put(onPayment, no("The owner gives money back."))
	c.refused("the deposit given back", act("settleReservationDeposit", id, map[string]any{"outcome": "return", "reason": "a gesture"}), onPayment, "The owner gives money back.")
	stands("a deposit nobody may give back", id, "cancelled held 80.00", 1)
	c.turnOff(onPayment)
	c.must("give it back", act("settleReservationDeposit", id, map[string]any{"outcome": "return", "reason": "a gesture"}), http.StatusOK)
	stands("a deposit given back", id, "cancelled returned 80.00", 2)

	late := party(2)
	c.exec(`UPDATE reservations SET reservation_time = now() - interval '1 hour' WHERE id = $1`, late)
	until := time.Now().UTC().Add(30 * time.Minute).Format("15:04")
	c.refused("a guest who may still come", act("markReservationNoShow", late, nil), key, "The guest still has until "+until+" to arrive. Mark the no-show after that.")
	c.turnOff(key)
	c.must("a no-show without the rule", act("markReservationNoShow", late, nil), http.StatusOK)
}

// supportRule is about tickets and cases alike.
func (c bookingsFlow) supportRule() {
	const key = "support.sla_policy"
	guest, vip := c.customer("active"), c.customer("vip")
	manager, supervisor, admin := c.as("manager"), c.as("supervisor"), c.as("company_admin")
	for _, desk := range []struct {
		entity, escalate string
		seenBySupervisor int
	}{{"Ticket", "escalateTicket", 1}, {"SupportCase", "escalateSupportCase", 0}} {
		request := func(customer string) string {
			c.t.Helper()
			return fmt.Sprint(c.must("a "+desk.entity, c.create(c.first, desk.entity, map[string]any{
				"subject": "Till jams", "customer_id": customer, "priority": "normal",
			}), http.StatusCreated).data["id"])
		}
		due := func(id string) any {
			c.t.Helper()
			raw, _ := c.read(desk.entity, id)["raw_payload"].(map[string]any)
			sla, _ := raw["sla_policy"].(map[string]any)
			return sla["resolution_hours"]
		}
		want := func(what, id string, hours float64) {
			c.t.Helper()
			if got := due(id); got != hours {
				c.t.Fatalf("%s: a %s is due in %v hours, want %v", what, desk.entity, got, hours)
			}
		}
		told := func(who *flowCompany, id string) int {
			return c.count("notifications WHERE auth_user_id = $1 AND entity_id = $2 AND type = 'ticket_assigned'", who.userID, id)
		}
		urgent := func(id string) {
			c.t.Helper()
			c.must("make it urgent", c.edit(c.first, desk.entity, id, map[string]any{"priority": "urgent"}), http.StatusOK)
		}
		without := func(when string) {
			c.t.Helper()
			id := request(vip)
			want("a VIP "+when, id, 72)
			urgent(id)
			want("made urgent "+when, id, 72)
			c.must("escalate it", c.do(c.first, desk.escalate, map[string]any{"id": id}), http.StatusOK)
			want("escalated "+when, id, 4)
			if n := told(manager, id) + told(supervisor, id) + told(admin, id); n != 0 {
				c.t.Fatalf("%d people were told of a %s escalated %s", n, desk.entity, when)
			}
		}
		without("before the rule")

		c.put(key, rule{
			reads:   []string{"priority", "customer_status", "category"},
			answers: []string{"first_response_hours", "resolution_hours", "escalation_role"},
			rows: [][]string{
				{`"urgent"`, ``, ``, `1`, `5`, `"supervisor"`},
				{`"high"`, ``, ``, `2`, `10`, `"manager"`},
				{``, `"vip"`, ``, `2`, `8`, `"supervisor"`},
				{``, ``, `"outage"`, `1`, `6`, `"supervisor"`},
				{``, ``, ``, `24`, `48`, `"supervisor"`},
			},
		})
		id := request(vip)
		want("a VIP under the rule", id, 8)
		broken := request(guest)
		want("another customer under the rule", broken, 48)
		c.must("say what it is about", c.edit(c.first, desk.entity, broken, map[string]any{"category": "Outage"}), http.StatusOK)
		want("an outage under the rule", broken, 6)
		c.must("escalate it", c.do(c.first, desk.escalate, map[string]any{"id": id}), http.StatusOK)
		want("escalated under the rule", id, 10)
		if told(manager, id) != 1 || told(supervisor, id)+told(admin, id) != 0 {
			c.t.Fatalf("a %s escalated to the manager told the manager %d times, the supervisor %d and the administrator %d",
				desk.entity, told(manager, id), told(supervisor, id), told(admin, id))
		}
		// A supervisor may see tickets and no cases, and work on neither: who
		// works on them hears of it too.
		c.must("escalate it again", c.do(c.first, desk.escalate, map[string]any{"id": id}), http.StatusOK)
		want("escalated again under the rule", id, 5)
		if told(manager, id) != 2 || told(admin, id) != 1 || told(supervisor, id) != desk.seenBySupervisor {
			c.t.Fatalf("a %s escalated to the supervisor told the manager %d times, the supervisor %d and the administrator %d",
				desk.entity, told(manager, id), told(supervisor, id), told(admin, id))
		}
		c.must("a note on it", c.edit(c.first, desk.entity, id, map[string]any{"description": "It jams at noon"}), http.StatusOK)
		want("with a note", id, 5)
		urgent(broken)
		want("made urgent under the rule", broken, 5)
		c.turnOff(key)
		without("after the rule")
	}
	offered := c.must("read the rule", c.ask(http.MethodGet, c.first, c.automation("/logic/"+key), nil), http.StatusOK).body
	for _, name := range []string{"customer_status", "category", "channel"} {
		if !strings.Contains(offered, name) {
			c.t.Fatalf("the editor does not offer %s: %.900s", name, offered)
		}
	}
}

// rulesOnCompleting: a rule on the status of a booking or a reservation counts
// for the button and for a plain save alike, so nothing is billed around it.
func (c bookingsFlow) rulesOnCompleting() {
	paid := func(key string) {
		c.t.Helper()
		c.put(key, rule{reads: []string{"new_status"}, answers: []string{"allowed", "message"}, rows: [][]string{
			{`"completed"`, `false`, `"Take the payment at the till first."`},
		}})
	}
	const bookings, tables = "record.appointment.status", "record.reservation.status"
	booking := c.booking(c.customer("active"), 3)
	paid(bookings)
	c.must("confirm it", c.do(c.first, "confirmBooking", map[string]any{"id": booking}), http.StatusOK)
	c.exec(`UPDATE appointments SET appointment_start = now() - interval '2 hours', appointment_end = now() - interval '1 hour' WHERE id = $1`, booking)
	c.refused("complete a booking", c.do(c.first, "completeBooking", map[string]any{"id": booking}), bookings, "Take the payment at the till first.")
	c.refused("save it as completed", c.edit(c.first, "Appointment", booking, map[string]any{"status": "completed"}), bookings, "Take the payment at the till first.")
	if n := c.count("appointments WHERE id = $1 AND status = 'confirmed' AND invoice_id IS NULL", booking); n != 1 {
		c.t.Fatal("the refused booking was billed or completed")
	}
	c.turnOff(bookings)
	c.must("complete it after the rule", c.do(c.first, "completeBooking", map[string]any{"id": booking}), http.StatusOK)

	party := c.must("a reservation", c.create(c.first, "Reservation", map[string]any{
		"name": "Mona", "party_size": 2, "reservation_time": inHours(3),
	}), http.StatusCreated).data["id"]
	c.exec(`UPDATE reservations SET reservation_time = now() - interval '1 hour' WHERE id = $1`, party)
	paid(tables)
	c.refused("save a reservation as completed", c.edit(c.first, "Reservation", party, map[string]any{"status": "completed"}), tables, "Take the payment at the till first.")
	c.turnOff(tables)
	c.must("save it as completed after the rule", c.edit(c.first, "Reservation", party, map[string]any{"status": "completed"}), http.StatusOK)
}

// show is a published event with a ticket type of each price: product is what
// an invoice sells to issue a paid ticket.
func (c bookingsFlow) show(price float64) (event, ticketType, product string) {
	c.t.Helper()
	made := func(what, entity string, fields map[string]any) string {
		c.t.Helper()
		return fmt.Sprint(c.must(what, c.create(c.first, entity, fields), http.StatusCreated).data["id"])
	}
	name := "Show " + uuid.NewString()[:8]
	event = made("an event", "Event", map[string]any{"name": name, "starts_at": inHours(200)})
	c.must("publish it", c.do(c.first, "publishEvent", map[string]any{"id": event}), http.StatusOK)
	kind := map[string]any{"name": name, "event_id": event, "status": "active", "price": price, "quantity_available": 10}
	if price > 0 {
		product = made("a ticket product", "Product", map[string]any{
			"name": name, "sku": "T-" + uuid.NewString()[:8], "price": price, "product_type": "service", "track_inventory": false,
		})
		kind["product_id"] = product
	}
	return event, made("a ticket type", "TicketType", kind), product
}

// rulesOnTickets: a rule on a ticket counts wherever one is issued or given
// back: at the box office, by an invoice and by a credit note.
func (c bookingsFlow) rulesOnTickets() {
	guest := c.customer("active")
	doorOnly, atTheDoor, _ := c.show(0)
	closed, _, admission := c.show(25)
	sell := func() answer {
		c.t.Helper()
		return c.create(c.first, "Invoice", map[string]any{
			"invoice_type": "sales", "status": "sent", "customer_id": guest,
			"items": []any{map[string]any{"product_id": admission, "quantity": 1, "unit_price": 25}},
		})
	}
	tickets := func(event, status string) int {
		c.t.Helper()
		return c.count("issued_tickets WHERE event_id = $1 AND status = $2", event, status)
	}
	credit := func(invoice string) answer {
		c.t.Helper()
		return c.do(c.first, "issueCreditNote", map[string]any{
			"invoice_id": invoice, "reason": "cannot come", "lines": []any{map[string]any{"line": 0, "quantity": 1}},
		})
	}
	give := func(payload map[string]any) answer {
		c.t.Helper()
		payload["ticket_type_id"] = atTheDoor
		return c.do(c.first, "issueTicket", payload)
	}

	const issuing = "record.issuedticket.create"
	c.put(issuing, rule{reads: []string{"event_id", "customer_id"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{`"` + doorOnly + `"`, `null`, `false`, `"Write down who the ticket is for."`},
		{`"` + closed + `"`, ``, `false`, `"Sales for this event are closed."`},
	}})
	c.refused("a ticket for nobody", give(map[string]any{}), issuing, "Write down who the ticket is for.")
	c.refused("an invoice that sells a ticket", sell(), issuing, "Sales for this event are closed.")
	if n := tickets(doorOnly, "issued") + tickets(closed, "issued"); n != 0 {
		c.t.Fatalf("%d refused tickets were issued", n)
	}
	free := c.must("a ticket for somebody", give(map[string]any{"customer_id": guest}), http.StatusOK).data["id"]
	c.turnOff(issuing)

	invoice := fmt.Sprint(c.must("the same invoice after the rule", sell(), http.StatusCreated).data["id"])
	const giving = "record.issuedticket.void"
	c.put(giving, rule{reads: []string{"event_id"}, answers: []string{"allowed", "message"}, rows: [][]string{
		{``, `false`, `"Tickets are not taken back."`},
	}})
	c.refused("a credit note for the ticket", credit(invoice), giving, "Tickets are not taken back.")
	c.refused("void a ticket", c.do(c.first, "voidTicket", map[string]any{"id": free, "reason": "a test"}), giving, "Tickets are not taken back.")
	if tickets(doorOnly, "issued") != 1 || tickets(closed, "issued") != 1 {
		c.t.Fatal("a refused ticket was voided")
	}
	c.must("call the event off all the same", c.do(c.first, "cancelEvent", map[string]any{"id": doorOnly, "reason": "a storm"}), http.StatusOK)
	if tickets(doorOnly, "voided") != 1 {
		c.t.Fatal("a ticket of the event that was called off still counts")
	}
	c.turnOff(giving)
	c.must("the credit note after the rule", credit(invoice), http.StatusOK)
	if tickets(closed, "voided") != 1 {
		c.t.Fatal("the credit note gave no ticket back")
	}
}

// cancelledEvent: the sessions of an event that is called off are called off
// with it, and a workflow on one starts.
func (c bookingsFlow) cancelledEvent() {
	input := func(name string, value any) map[string]any { return map[string]any{"name": name, "value": value} }
	path := c.automation("/workflows")
	id := fmt.Sprint(c.must("save the workflow", c.ask(http.MethodPost, c.first, path, map[string]any{
		"name": "Free the hall", "trigger": "erp_event", "enabled": true,
		"nodes": []map[string]any{
			{"id": "trigger", "name": "A session changes status", "type": "receive-erp-event", "x": 80, "y": 160, "inputs": []map[string]any{
				input("eventName", "entity.status_changed"), input("entityType", "EventSession"),
			}},
			{"id": "note", "name": "Leave a note", "type": "erp-update-entity", "x": 420, "y": 160, "inputs": []map[string]any{
				input("entityType", "EventSession"), input("entityId", "{{entity.id}}"), input("data", map[string]any{"description": "The hall is free"}),
			}},
		},
		"edges": []map[string]any{{"id": "e1", "source": "trigger", "target": "note"}},
	}), http.StatusCreated).data["id"])
	c.must("publish the workflow", c.ask(http.MethodPost, c.first, path+"/"+id+"/publish", map[string]any{"changeSummary": "a test"}), http.StatusOK)

	c.soon("a session that is called off starts the workflow", func() bool {
		event, _, _ := c.show(0)
		session := c.must("a session", c.create(c.first, "EventSession", map[string]any{
			"name": "Morning", "event_id": event, "starts_at": inHours(200),
		}), http.StatusCreated).data["id"]
		c.must("call the event off", c.do(c.first, "cancelEvent", map[string]any{"id": event, "reason": "a storm"}), http.StatusOK)
		if n := c.count("event_sessions WHERE id = $1 AND status = 'cancelled'", session); n != 1 {
			c.t.Fatal("the session of the event stayed as it was")
		}
		until := time.Now().Add(3 * time.Second)
		for time.Now().Before(until) {
			if c.count("event_sessions WHERE id = $1 AND description = 'The hall is free'", session) == 1 {
				return true
			}
			time.Sleep(100 * time.Millisecond)
		}
		return false
	})
	version := c.must("read the workflow", c.ask(http.MethodGet, c.first, path+"/"+id, nil), http.StatusOK).data["updatedAt"]
	c.must("turn the workflow off", c.ask(http.MethodPatch, c.first, path+"/"+id+"/enabled", map[string]any{"enabled": false, "version": version}), http.StatusOK)
}
