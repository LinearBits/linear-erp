//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// visit is a request from the street: no session, from address ip.
func (w *commsWorld) visit(ip, method, path string, body any) (int, map[string]any, string) {
	w.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		w.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":4000"
	rec := httptest.NewRecorder()
	w.public.ServeHTTP(rec, req)
	var out struct {
		Data json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	data := map[string]any{}
	if err := json.Unmarshal(out.Data, &data); err != nil {
		data = map[string]any{}
	}
	return rec.Code, data, rec.Body.String()
}

// times are the free times the page (or a visit link, in body) offers on day.
func (w *commsWorld) times(raw string, day time.Time) []string {
	w.t.Helper()
	var out struct {
		Data []struct {
			Date  string   `json:"date"`
			Times []string `json:"times"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		w.t.Fatalf("%v: %s", err, raw)
	}
	for _, d := range out.Data {
		if d.Date == day.Format(time.DateOnly) {
			return d.Times
		}
	}
	w.t.Fatalf("no %s in %s", day.Format(time.DateOnly), raw)
	return nil
}

func (w *commsWorld) freeTimes(link, service string, day time.Time) []string {
	w.t.Helper()
	code, _, raw := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+link+"/times?service_id="+service+"&from="+day.Format(time.DateOnly), nil)
	if code != http.StatusOK {
		w.t.Fatalf("times: %d %s", code, raw)
	}
	return w.times(raw, day)
}

type bookingPage struct {
	link, service string
	staff         []string
	settings      map[string]any
}

// openPage opens the company's page: every day 9 to 12, half-hour visits.
func (w *commsWorld) openPage(staff int) bookingPage {
	w.t.Helper()
	p := bookingPage{service: w.bookingService("Haircut", 30, 1)}
	for range staff {
		p.staff = append(p.staff, w.employee("Private Name"))
	}
	hours := []map[string]any{}
	for day := range 7 {
		hours = append(hours, map[string]any{"day": day, "from": "09:00", "to": "12:00"})
	}
	p.settings = map[string]any{
		"open": true, "hours": hours, "staff_ids": p.staff, "service_ids": []string{p.service},
		"slot_minutes": 30, "notice_hours": 2, "days_ahead": 30, "message": "Ring the bell.",
	}
	p.link = w.call("saveBookingPage", p.settings)["link"].(string)
	return p
}

func guest(p bookingPage, start time.Time, email string) map[string]any {
	return map[string]any{
		"service_id": p.service, "start": start.Format(time.RFC3339), "name": "Nour", "email": email,
		"phone": "555 0199", "notes": "First visit", "request_id": uuid.NewString(),
	}
}

func TestBookingPageIsClosedUntilSwitchedOn(t *testing.T) {
	w := bookingsWorld(t, true)
	if got := w.call("getBookingPage", nil); got["open"] != false || got["link"] != "" {
		t.Fatalf("a new company's page = %v", got)
	}
	if body := w.refuse(http.MethodPost, "/functions/saveBookingPage", map[string]any{"open": true, "slot_minutes": 30, "days_ahead": 30}); !strings.Contains(body, "service") {
		t.Fatalf("an empty page opened: %s", body)
	}
	p := w.openPage(1)
	code, page, raw := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+p.link, nil)
	if code != http.StatusOK || page["message"] != "Ring the bell." || len(page["services"].([]any)) != 1 {
		t.Fatalf("page: %d %s", code, raw)
	}
	for _, private := range []string{w.tenantID, w.companyID, p.staff[0], "Private Name"} {
		if strings.Contains(raw, private) {
			t.Fatalf("the page shows %q: %s", private, raw)
		}
	}
	// Closed, replaced and made-up links answer alike.
	p.settings["open"] = false
	w.call("saveBookingPage", p.settings)
	_, _, closed := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+p.link, nil)
	p.settings["open"] = true
	w.call("saveBookingPage", p.settings)
	fresh := w.call("replaceBookingPageLink", nil)["link"].(string)
	_, _, replaced := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+p.link, nil)
	unknown, _, madeUp := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+strings.Repeat("x", 16), nil)
	if unknown != http.StatusNotFound || closed != madeUp || replaced != madeUp {
		t.Fatalf("answers differ:\n%s\n%s\n%s", closed, replaced, madeUp)
	}
	if code, _, _ := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+fresh, nil); code != http.StatusOK {
		t.Fatalf("the new link: %d", code)
	}
	if code, _, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(2, 9), "a@example.com")); code != http.StatusNotFound {
		t.Fatalf("booked through a replaced link: %d", code)
	}
	w.bookingsOff = true
	if _, _, off := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+fresh, nil); off != madeUp {
		t.Fatalf("a workspace without the app: %s", off)
	}
}

// A deleted workspace keeps its data for a while, and a workspace or company
// that is switched off keeps it too. None takes bookings nobody will see.
func TestBookingPageOfAClosedWorkspaceIsGone(t *testing.T) {
	w := bookingsWorld(t, true)
	p := w.openPage(1)
	_, booked, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(3, 9), "nour@example.com"))
	token := map[string]any{"token": booked["token"]}
	for i, change := range []string{
		`UPDATE tenants SET deleted_at = now() WHERE id = $1`,
		`UPDATE tenants SET deleted_at = NULL, is_active = false WHERE id = $1`,
		`WITH back AS (UPDATE tenants SET is_active = true WHERE id = $1) UPDATE companies SET is_active = false WHERE tenant_id = $1`,
	} {
		name := []string{"deleted", "switched off", "company switched off"}[i]
		w.exec(change, w.tenantID)
		if code, _, raw := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+p.link, nil); code != http.StatusNotFound {
			t.Errorf("%s: the page: %d %s", name, code, raw)
		}
		if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(4, 9), "late@example.com")); code != http.StatusNotFound {
			t.Errorf("%s: booked: %d %s", name, code, raw)
		}
		if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/view", token); code != http.StatusNotFound {
			t.Errorf("%s: a visitor's own booking: %d %s", name, code, raw)
		}
	}
	w.exec(`UPDATE companies SET is_active = true WHERE tenant_id = $1`, w.tenantID)
	if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/view", token); code != http.StatusOK {
		t.Fatalf("after it was brought back: %d %s", code, raw)
	}
}

func TestVisitorBooksMovesAndCancels(t *testing.T) {
	w := bookingsWorld(t, true)
	p := w.openPage(1)
	day := w.inDays(3, 0)
	if got := w.freeTimes(p.link, p.service, day); len(got) != 6 || got[0] != w.inDays(3, 9).Format(time.RFC3339) {
		t.Fatalf("times = %v", got)
	}
	req := guest(p, w.inDays(3, 9), "nour@example.com")
	spam := guest(p, w.inDays(4, 9), "victim@example.com")
	spam["name"] = "Win a prize at evil.example.org"
	w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, spam)
	w.deliver()
	if m := w.box.To("victim@example.com"); len(m) != 1 || strings.Contains(m[0].Subject+m[0].Text+m[0].HTML, "evil") {
		t.Fatalf("a stranger's text left in the company's name: %+v", m)
	}
	code, booked, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, req)
	if code != http.StatusOK || booked["status"] != "booked" || booked["service"] != "Haircut" || booked["emailed"] != true {
		t.Fatalf("book: %d %s", code, raw)
	}
	token := booked["token"].(string)
	// The form sent again is the same booking; with another address it is not.
	if _, again, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, req); again["token"] != token {
		t.Fatalf("sent twice: %s", raw)
	}
	stolen := guest(p, w.inDays(3, 10), "thief@example.com")
	stolen["request_id"] = req["request_id"]
	if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, stolen); code < 400 || strings.Contains(raw, token) {
		t.Fatalf("another visitor's request id: %d %s", code, raw)
	}
	if n := w.text(`SELECT count(*) || '|' || min(staff_id) || '|' || min(name) FROM appointments WHERE tenant_id = $1 AND invitee_email = 'nour@example.com'`, w.tenantID); n != "1|"+p.staff[0]+"|Nour" {
		t.Fatalf("appointments = %s", n)
	}
	if got := w.freeTimes(p.link, p.service, day); len(got) != 5 || slices.Contains(got, w.inDays(3, 9).Format(time.RFC3339)) {
		t.Fatalf("after the booking: %v", got)
	}
	w.wantMails("nour@example.com", "Your appointment on "+dayText(w.inDays(3, 9)))
	if m := w.box.To("nour@example.com")[0]; !strings.Contains(m.Text, "https://shop.example.com/erp/book/manage#"+token) {
		t.Fatalf("mail without the link: %s", m.Text)
	}

	_, _, raw = w.visit("10.0.0.1", http.MethodPost, "/booking-visits/times", map[string]any{"token": token, "from": day.Format(time.DateOnly), "days": 1})
	if got := w.times(raw, day); !slices.Contains(got, w.inDays(3, 9).Format(time.RFC3339)) {
		t.Fatalf("its own time is taken: %v", got)
	}
	to := w.inDays(3, 11).Format(time.RFC3339)
	if code, moved, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/move", map[string]any{"token": token, "start": to}); code != http.StatusOK || moved["start"] != to {
		t.Fatalf("move: %d %s", code, raw)
	}
	w.deliver()
	for range 2 {
		if code, off, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/cancel", map[string]any{"token": token}); code != http.StatusOK || off["status"] != "cancelled" {
			t.Fatalf("cancel: %d %s", code, raw)
		}
	}
	w.wantMails("nour@example.com", "Your appointment on "+dayText(w.inDays(3, 9)),
		"Your appointment is now on "+dayText(w.inDays(3, 11)), "Your appointment on "+dayText(w.inDays(3, 11))+" is cancelled")
	if got := w.freeTimes(p.link, p.service, day); len(got) != 6 {
		t.Fatalf("the cancelled time is still taken: %v", got)
	}
	if code, _, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/move", map[string]any{"token": token, "start": to}); code < 400 {
		t.Fatal("moved a cancelled booking")
	}
}

func TestTwoVisitorsCannotTakeOneTime(t *testing.T) {
	w := bookingsWorld(t, false)
	p := w.openPage(2)
	start := w.inDays(2, 10)
	var wg sync.WaitGroup
	codes := make([]int, 6)
	bodies := make([]string, len(codes))
	for i := range codes {
		wg.Go(func() {
			codes[i], _, bodies[i] = w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, start, uuid.NewString()[:8]+"@example.com"))
		})
	}
	wg.Wait()
	ok := 0
	for i, code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			if !strings.Contains(bodies[i], "just taken") {
				t.Fatalf("refusal = %s", bodies[i])
			}
		default:
			t.Fatalf("%d %s", code, bodies[i])
		}
	}
	// Two people work: two bookings, one each.
	if got := w.text(`SELECT count(*) || '|' || count(DISTINCT staff_id) FROM appointments WHERE tenant_id = $1`, w.tenantID); ok != 2 || got != "2|2" {
		t.Fatalf("%d said yes, stored %s", ok, got)
	}

	// The front desk takes a time while a visitor looks at it.
	at := w.inDays(2, 11)
	for _, staff := range p.staff {
		w.appointment(map[string]any{"appointment_start": at.Format(time.RFC3339), "staff_id": staff})
	}
	if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, at, "late@example.com")); code != http.StatusConflict {
		t.Fatalf("a taken time: %d %s", code, raw)
	}
}

// closedOn is HR's work calendar with one company holiday.
type closedOn struct {
	plugincaps.HRCalendarPort
	day time.Time
}

func (c closedOn) CompanyWorkCalendar(context.Context, string, string, time.Time, time.Time) (plugincaps.WorkCalendar, error) {
	y, m, d := c.day.Date()
	return plugincaps.WorkCalendar{Holidays: map[time.Time]bool{time.Date(y, m, d, 0, 0, 0, 0, time.UTC): true}}, nil
}

func TestBookingPageOffersOnlyWhatIsOpen(t *testing.T) {
	w := bookingsWorld(t, false)
	pluginkit.RegisterCapabilityBindings(w.deps.Registry,
		pluginkit.BindCapability(plugincaps.CapHRCalendar, closedOn{day: w.inDays(7, 0)}))
	p := w.openPage(1)
	hidden := w.bookingService("Staff only", 30, 1)
	for name, req := range map[string]map[string]any{
		"outside the hours":  guest(p, w.inDays(2, 14), "a@example.com"),
		"in the past":        guest(p, w.inDays(-1, 10), "a@example.com"),
		"too far ahead":      guest(p, w.inDays(45, 10), "a@example.com"),
		"between two times":  guest(p, w.inDays(2, 10).Add(7*time.Minute), "a@example.com"),
		"without an address": guest(p, w.inDays(2, 10), "not an address"),
		"a service not on it": func() map[string]any {
			r := guest(p, w.inDays(2, 10), "a@example.com")
			r["service_id"] = hidden
			return r
		}(),
		"filled in by a programme": func() map[string]any { r := guest(p, w.inDays(2, 10), "a@example.com"); r["website"] = "x"; return r }(),
	} {
		if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, req); code < 400 || code >= 500 {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	day := w.inDays(5, 0)
	kind := uuid.NewString()
	w.exec(`INSERT INTO leave_types (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Annual')`, kind, w.tenantID, w.companyID)
	w.exec(`INSERT INTO leave_requests (id, tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, status, days)
		VALUES ($1, $2, $3, $4, $5, $6::date, $6::date, 'approved', 1)`,
		uuid.NewString(), w.tenantID, w.companyID, p.staff[0], kind, day.Format(time.DateOnly))
	if got := w.freeTimes(p.link, p.service, day); len(got) != 0 {
		t.Fatalf("times on a day off: %v", got)
	}
	if got := w.freeTimes(p.link, p.service, w.inDays(6, 0)); len(got) != 6 {
		t.Fatalf("times the day after: %v", got)
	}
	if got := w.freeTimes(p.link, p.service, w.inDays(7, 0)); len(got) != 0 {
		t.Fatalf("times on a company holiday: %v", got)
	}
}

func TestBookingPageStaysInItsCompany(t *testing.T) {
	w := bookingsWorld(t, false)
	p := w.openPage(1)
	_, booked, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(2, 9), "nour@example.com"))
	token := booked["token"].(string)

	// A second tenant's page and service: neither page reaches the other's.
	mine := *w
	mine.tenantID, mine.companyID = uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(w.ctx, t, w.db, mine.tenantID, mine.companyID, "IT Rival", "Rival Barber")
	rival := mine.openPage(1)
	if code, _, raw := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+rival.link+"/times?service_id="+p.service, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("another company's service: %d %s", code, raw)
	}
	if got := w.freeTimes(rival.link, rival.service, w.inDays(2, 0)); len(got) != 6 {
		t.Fatalf("another company's booking took a time: %v", got)
	}
	settings := rival.settings
	settings["staff_ids"] = p.staff
	if body := mine.refuse(http.MethodPost, "/functions/saveBookingPage", settings); strings.Contains(body, "Private Name") {
		t.Fatalf("another company's employee: %s", body)
	}
	if got := mine.call("getBookingPage", nil); got["link"] != rival.link {
		t.Fatalf("page = %v", got)
	}

	// Row security on its own: another tenant's session sees no page.
	var seen int
	ctx := tenant.WithScope(w.ctx, tenant.Scope{TenantID: mine.tenantID, CompanyID: mine.companyID})
	if err := w.app.QueryRow(ctx, `SELECT count(*) FROM booking_pages WHERE tenant_id = $1`, w.tenantID).Scan(&seen); err != nil || seen != 0 {
		t.Fatalf("seen = %d, %v", seen, err)
	}

	// The visit link shows the visit, not who else comes; a wrong one nothing.
	code, visit, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/view", map[string]any{"token": token})
	if code != http.StatusOK || visit["service"] != "Haircut" || strings.Contains(raw, "nour@example.com") {
		t.Fatalf("visit: %d %s", code, raw)
	}
	if code, _, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/view", map[string]any{"token": token + "x"}); code != http.StatusNotFound {
		t.Fatalf("a wrong visit link: %d", code)
	}
	w.exec(`UPDATE appointments SET booking_origin = 'interview' WHERE manage_token = $1`, token)
	if code, _, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/view", map[string]any{"token": token}); code != http.StatusNotFound {
		t.Fatalf("a link of the host's scheduler: %d", code)
	}
}

func TestBookingPageHoldsBackAFlood(t *testing.T) {
	w := bookingsWorld(t, false)
	p := w.openPage(3)
	// One address may have five visits ahead.
	for i := range 6 {
		code, _, raw := w.visit("10.0.0.7", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(2, 9).Add(time.Duration(i)*30*time.Minute), "Greedy@example.com"))
		if want := map[bool]int{true: http.StatusOK, false: http.StatusConflict}[i < 5]; code != want {
			t.Fatalf("booking %d: %d %s", i+1, code, raw)
		}
	}
	// One network address may send twenty forms an hour.
	limited := 0
	for range 20 {
		if code, _, _ := w.visit("10.0.0.7", http.MethodPost, "/booking-pages/"+p.link, map[string]any{}); code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited != 6 {
		t.Fatalf("%d of 20 forms were held back, want 6", limited)
	}
	if code, _, _ := w.visit("10.0.0.8", http.MethodGet, "/booking-pages/"+p.link, nil); code != http.StatusOK {
		t.Fatalf("somebody else: %d", code)
	}
}

func TestBookingPageOfASuspendedWorkspaceIsClosed(t *testing.T) {
	w := bookingsWorld(t, true)
	p := w.openPage(1)
	_, booked, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(3, 9), "nour@example.com"))
	token := booked["token"].(string)
	for name, sql := range map[string]string{
		"suspended": `UPDATE tenants SET is_active = $2 WHERE id = $1`,
		"deleted":   `UPDATE tenants SET deleted_at = CASE WHEN $2 THEN NULL ELSE now() END WHERE id = $1`,
		"closed":    `UPDATE companies SET is_active = $2 WHERE tenant_id = $1`,
	} {
		w.exec(sql, w.tenantID, false)
		if code, _, raw := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+p.link, nil); code != http.StatusNotFound {
			t.Errorf("%s: the page answers %d %s", name, code, raw)
		}
		if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(4, 9), "late@example.com")); code != http.StatusNotFound {
			t.Errorf("%s: took a booking: %d %s", name, code, raw)
		}
		if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/view", map[string]any{"token": token}); code != http.StatusNotFound {
			t.Errorf("%s: the visit link answers %d %s", name, code, raw)
		}
		w.exec(sql, w.tenantID, true)
		if code, _, raw := w.visit("10.0.0.1", http.MethodGet, "/booking-pages/"+p.link, nil); code != http.StatusOK {
			t.Errorf("%s: after it came back: %d %s", name, code, raw)
		}
	}
}

// Somebody who left stays on the page until it is saved again, and gets no
// visits meanwhile: none now, and none after a last day that is already set.
func TestBookingPageOffersNobodyWhoLeft(t *testing.T) {
	w := bookingsWorld(t, false)
	p := w.openPage(2)
	last := w.inDays(4, 0)
	w.exec(`UPDATE employees SET termination_date = $2::date, leaving_status = 'resigned' WHERE id = $1`, p.staff[0], last.Format(time.DateOnly))
	for days, want := range map[int]string{4: p.staff[0], 5: p.staff[1]} {
		email := uuid.NewString()[:8] + "@example.com"
		if code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(days, 9), email)); code != http.StatusOK {
			t.Fatalf("day %d: %d %s", days, code, raw)
		}
		if got := w.text(`SELECT staff_id FROM appointments WHERE tenant_id = $1 AND invitee_email = $2`, w.tenantID, email); got != want {
			t.Errorf("day %d is with %s, want %s", days, got, want)
		}
	}
	_, booked, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(3, 10), "nour@example.com"))
	for _, id := range p.staff {
		w.exec(`UPDATE employees SET employment_status = 'terminated', termination_date = NULL WHERE id = $1`, id)
		if id == p.staff[0] {
			// Their visit can be given to somebody who still works here.
			to := w.inDays(5, 11).Format(time.RFC3339)
			code, _, raw := w.visit("10.0.0.1", http.MethodPost, "/booking-visits/move", map[string]any{"token": booked["token"], "start": to})
			if got := w.text(`SELECT staff_id FROM appointments WHERE tenant_id = $1 AND invitee_email = 'nour@example.com'`, w.tenantID); code != http.StatusOK || got != p.staff[1] {
				t.Errorf("moved to %s: %d %s", got, code, raw)
			}
		}
	}
	if got := w.freeTimes(p.link, p.service, w.inDays(2, 0)); len(got) != 0 {
		t.Errorf("times with nobody left: %v", got)
	}
}

// A guest types the address the shop writes to. Neither booking and calling
// off again nor moving one visit about fills somebody's mailbox, however many
// network addresses the guest has.
func TestAGuestCannotFillSomebodysMailbox(t *testing.T) {
	w := bookingsWorld(t, true)
	p := w.openPage(1)
	ip := 0
	send := func(path string, body map[string]any) (int, map[string]any) {
		ip++
		code, data, raw := w.visit(fmt.Sprintf("10.1.0.%d", ip), http.MethodPost, path, body)
		if code != http.StatusOK && code != http.StatusConflict {
			t.Fatalf("%s: %d %s", path, code, raw)
		}
		w.deliver() // the worker sends a mail as soon as it is queued
		w.now = w.now.Add(time.Second)
		return code, data
	}
	token := ""
	for range 12 {
		code, booked := send("/booking-pages/"+p.link, guest(p, w.inDays(3, 9), "victim@example.com"))
		if code != http.StatusOK {
			break
		}
		token = booked["token"].(string)
		send("/booking-visits/cancel", map[string]any{"token": token})
	}
	_, booked := send("/booking-pages/"+p.link, guest(p, w.inDays(4, 9), "other@example.com"))
	for i := range 20 {
		send("/booking-visits/move", map[string]any{"token": booked["token"], "start": w.inDays(4, 9+i%2).Format(time.RFC3339)})
	}
	for _, address := range []string{"victim@example.com", "other@example.com"} {
		if n := len(w.box.To(address)); n > 12 {
			t.Errorf("%s was sent %d mails", address, n)
		}
	}
	if code, _ := send("/booking-pages/"+p.link, guest(p, w.inDays(5, 9), "somebody@example.com")); code != http.StatusOK {
		t.Errorf("another customer cannot book: %d", code)
	}
	if code, _ := send("/booking-visits/cancel", map[string]any{"token": booked["token"]}); code != http.StatusOK {
		t.Errorf("a visit that can no longer be moved cannot be called off: %d", code)
	}
}

// A workspace that was deleted or switched off takes no bookings and writes to
// nobody, and does both again once it is back.
func TestAClosedWorkspaceHasNoBookingPage(t *testing.T) {
	w := bookingsWorld(t, true)
	p := w.openPage(1)
	_, booked, _ := w.visit("10.0.0.1", http.MethodPost, "/booking-pages/"+p.link, guest(p, w.inDays(2, 9), "nour@example.com"))
	for name, state := range map[string][2]string{
		"a deleted workspace":       {`UPDATE tenants SET deleted_at = now(), is_active = false WHERE id = $1`, `UPDATE tenants SET deleted_at = NULL, is_active = true WHERE id = $1`},
		"a suspended workspace":     {`UPDATE tenants SET is_active = false WHERE id = $1`, `UPDATE tenants SET is_active = true WHERE id = $1`},
		"a company switched off":    {`UPDATE companies SET is_active = false WHERE tenant_id = $1`, `UPDATE companies SET is_active = true WHERE tenant_id = $1`},
		"a company that was closed": {`UPDATE companies SET deleted_at = now() WHERE tenant_id = $1`, `UPDATE companies SET deleted_at = NULL WHERE tenant_id = $1`},
	} {
		w.exec(state[0], w.tenantID)
		if code, _, raw := w.visit("10.0.0.2", http.MethodGet, "/booking-pages/"+p.link, nil); code != http.StatusNotFound {
			t.Errorf("%s shows its page: %d %s", name, code, raw)
		}
		if code, _, raw := w.visit("10.0.0.2", http.MethodPost, "/booking-visits/view", map[string]any{"token": booked["token"]}); code != http.StatusNotFound {
			t.Errorf("%s shows a visit: %d %s", name, code, raw)
		}
		w.deliver()
		if n := len(w.box.To("nour@example.com")); n != 0 {
			t.Errorf("%s sent %d mails", name, n)
		}
		w.exec(state[1], w.tenantID)
	}
	if code, _, raw := w.visit("10.0.0.2", http.MethodGet, "/booking-pages/"+p.link, nil); code != http.StatusOK {
		t.Fatalf("the workspace is back: %d %s", code, raw)
	}
	w.deliver()
	w.wantMails("nour@example.com", "Your appointment on "+dayText(w.inDays(2, 9)))
}
