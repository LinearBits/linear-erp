//go:build integration

package http_test

import (
	"context"
	"maps"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	hridentity "github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	hrtypes "github.com/LinearBits/linear-erp/internal/modules/hr/types"
	supportmodule "github.com/LinearBits/linear-erp/internal/modules/support"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	ticketsmodule "github.com/LinearBits/linear-erp/internal/modules/tickets"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/jobs"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// noticesWorld is a commsWorld whose company also gets the ERP's own notices.
func noticesWorld(t *testing.T) *commsWorld {
	w := newCommsWorld(t,
		func(d pluginkit.ServiceDeps) pluginkit.Module { return ticketsmodule.NewModule(d) },
		func(d pluginkit.ServiceDeps) pluginkit.Module { return supportmodule.NewModule(d) },
	)
	systemservice.RegisterGlobalCRUDEntities(w.deps, nil)
	systemservice.RegisterBusinessNotifications(w.bus, w.deps)
	return w
}

type noticeRow struct {
	User, Kind, Title, Message, Link string
	Read                             bool
}

func (w *commsWorld) notices(kind string) map[string][]noticeRow {
	w.t.Helper()
	rows, err := w.db.Query(w.ctx, `SELECT auth_user_id, type, title, message, action_url, is_read FROM notifications
		WHERE tenant_id = $1 AND company_id = $2 AND type = $3 ORDER BY created_at`, w.tenantID, w.companyID, kind)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][]noticeRow{}
	for rows.Next() {
		var n noticeRow
		if err := rows.Scan(&n.User, &n.Kind, &n.Title, &n.Message, &n.Link, &n.Read); err != nil {
			w.t.Fatal(err)
		}
		out[n.User] = append(out[n.User], n)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

// monitor runs the ERP monitors as the hourly job does: their events reach
// the subscribers through the bus.
func (w *commsWorld) monitor() {
	w.t.Helper()
	repo := repository.NewPostgresEntityRepository(w.db)
	jobs.RunERPMonitors(w.ctx, repo, w.deps.TxMgr, &jobs.DomainEventPublisher{Bus: w.bus},
		func(_ context.Context, tenantID, _ string) bool { return tenantID == w.tenantID })
}

func TestAssigneeIsToldOnceOfATicket(t *testing.T) {
	w := noticesWorld(t)
	manager, agent, second := w.member("manager"), w.member("manager"), w.member("manager")
	cashier := w.member("cashier")
	id := w.must(http.MethodPost, "/entities/Ticket", map[string]any{"subject": "Till jams", "assigned_to_id": agent, "priority": "urgent"})["id"].(string)
	got := w.notices("ticket_assigned")
	if len(got) != 1 || len(got[agent]) != 1 || got[agent][0].Title != "Ticket for you: TKT-000001 Till jams" || got[agent][0].Link != "/erp/support/ticket?id="+id {
		t.Fatalf("notices = %+v", got)
	}
	// Saved again with the same person on it, or taken by oneself: no news.
	w.must(http.MethodPut, "/entities/Ticket/"+id, map[string]any{"subject": "Till jams a lot", "assigned_to_id": agent})
	w.sendAs(manager, w.companyID, http.MethodPut, "/entities/Ticket/"+id, map[string]any{"assigned_to_id": manager})
	if got := w.notices("ticket_assigned"); len(got) != 1 || len(got[agent]) != 1 {
		t.Fatalf("after saves without news: %+v", got)
	}
	w.must(http.MethodPut, "/entities/Ticket/"+id, map[string]any{"assigned_to_id": second})
	w.must(http.MethodPost, "/entities/SupportCase", map[string]any{"subject": "Refund", "assigned_to_id": second})
	// Somebody whose role does not show tickets is not told its subject.
	w.must(http.MethodPost, "/entities/Ticket", map[string]any{"subject": "Private", "assigned_to_id": cashier})
	got = w.notices("ticket_assigned")
	if len(got[second]) != 2 || !strings.HasPrefix(got[second][1].Title, "Case for you: CASE-000001") || len(got[cashier]) != 0 {
		t.Fatalf("notices = %+v", got)
	}
}

func TestLateTicketsReachWhoCanActOnce(t *testing.T) {
	w := noticesWorld(t)
	agent, other := w.member("manager"), w.member("manager")
	cashier := w.member("cashier")
	assigned := w.must(http.MethodPost, "/entities/Ticket", map[string]any{"subject": "Slow till", "assigned_to_id": agent, "priority": "urgent", "opened_at": time.Now().Add(-2 * time.Hour).Format(time.RFC3339)})["id"].(string)
	w.must(http.MethodPost, "/entities/Ticket", map[string]any{"subject": "On time", "priority": "urgent"})
	w.monitor()
	w.monitor()
	got := w.notices("late_ticket")
	if len(got) != 1 || len(got[agent]) != 1 || got[agent][0].Title != "TKT-000001 is still waiting for a reply" {
		t.Fatalf("notices = %+v", got)
	}
	// Two tickets nobody has: everyone who works tickets hears, on one line.
	for _, subject := range []string{"No power", "No paper"} {
		w.must(http.MethodPost, "/entities/Ticket", map[string]any{"subject": subject, "priority": "urgent", "opened_at": time.Now().Add(-3 * time.Hour).Format(time.RFC3339)})
	}
	w.monitor()
	w.monitor()
	got = w.notices("late_ticket")
	if len(got[other]) != 1 || got[other][0].Title != "2 tickets are late" || !strings.Contains(got[other][0].Message, "TKT-000003") ||
		len(got[agent]) != 1 || got[agent][0].Title != "3 tickets are late" || len(got[cashier]) != 0 {
		t.Fatalf("notices = %+v", got)
	}
	// An answered ticket is not late for a reply; its resolution still is.
	w.exec(`UPDATE tickets SET first_response_at = now(), opened_at = now() - interval '9 hours' WHERE id = $1`, assigned)
	w.monitor()
	if got := w.notices("late_ticket")[agent]; len(got) != 1 || got[0].Title != "4 tickets are late" {
		t.Fatalf("notices = %+v", got)
	}
}

func TestALateTicketNobodyHasReachesTheRoleOfTheCompanysOwnRule(t *testing.T) {
	w := noticesWorld(t)
	manager, admin, supervisor := w.member("manager"), w.member("company_admin"), w.member("supervisor")
	late := func(subject, role string, own bool) {
		id := w.must(http.MethodPost, "/entities/Ticket", map[string]any{"subject": subject, "priority": "urgent", "opened_at": time.Now().Add(-3 * time.Hour).Format(time.RFC3339)})["id"]
		w.exec(`UPDATE tickets SET raw_payload = jsonb_set(raw_payload, '{sla_policy}', jsonb_build_object('escalation_role', $2::text, 'own_rule', $3::boolean)) WHERE id = $1`, id, role, own)
		w.monitor()
	}
	expect := func(what string, want map[string]string) {
		t.Helper()
		got := map[string]string{}
		for who, rows := range w.notices("late_ticket") {
			got[who] = rows[0].Title
		}
		if !maps.Equal(got, want) {
			t.Fatalf("%s: told %v, want %v", what, got, want)
		}
	}
	late("No power", "Manager", true)
	expect("the role of the company's own rule", map[string]string{manager: "TKT-000001 is still waiting for a reply"})
	late("No paper", "supervisor", true)
	expect("a role that may only read it", map[string]string{
		manager: "2 tickets are late", admin: "TKT-000002 is still waiting for a reply", supervisor: "TKT-000002 is still waiting for a reply",
	})
	late("No light", "manager", false)
	expect("the example every company starts with", map[string]string{
		manager: "3 tickets are late", admin: "2 tickets are late", supervisor: "TKT-000002 is still waiting for a reply",
	})
}

func (w *commsWorld) lowStock(product, name string) events.Event {
	return events.Event{
		Type: events.StockLow, TenantID: w.tenantID, CompanyID: w.companyID, EntityID: product, Timestamp: time.Now(),
		DedupKey: uuid.NewString(), Payload: map[string]any{"product_id": product, "product_name": name, "quantity": 3, "min_level": 5},
	}
}

func TestLowStockTellsStockKeepersOnOneLine(t *testing.T) {
	w := noticesWorld(t)
	keeper := w.member("inventory_manager")
	branchKeeper := w.member("inventory_manager", uuid.NewString())
	muted := w.member("inventory_manager")
	cashier := w.member("cashier")
	w.exec(`INSERT INTO user_preferences (id, tenant_id, user_id, notification_preferences) VALUES ($1, $2, $3, '{"inApp":{"low_stock":false},"email":{"low_stock":true}}')`,
		uuid.NewString(), w.tenantID, muted)
	first := w.lowStock("p1", "Blue mug")
	w.bus.Publish(w.ctx, first)
	w.bus.Publish(w.ctx, first) // delivered again
	if got := w.notices("low_stock"); len(got[keeper]) != 1 || got[keeper][0].Title != "Blue mug is running low" || got[keeper][0].Message != "3 left. Its reorder level is 5." {
		t.Fatalf("notices = %+v", got)
	}
	w.exec(`UPDATE notifications SET is_read = true WHERE auth_user_id = $1`, keeper)
	// Two at once: one line, nothing lost.
	var wg sync.WaitGroup
	for _, name := range []string{"Red mug", "Green mug", "Tea"} {
		wg.Go(func() { w.bus.Publish(w.ctx, w.lowStock("p-"+name, name)) })
	}
	wg.Wait()
	got := w.notices("low_stock")
	if len(got[keeper]) != 1 || got[keeper][0].Title != "4 products are running low" || got[keeper][0].Read || !strings.Contains(got[keeper][0].Message, "Tea (3 left)") {
		t.Fatalf("notices = %+v", got[keeper])
	}
	if len(got[branchKeeper]) != 0 || len(got[cashier]) != 0 {
		t.Fatalf("people without the permission or the whole company were told: %+v", got)
	}
	if len(got[muted]) != 1 || !got[muted][0].Read {
		t.Fatalf("the muted line = %+v, want one that does not ring", got[muted])
	}
	// The email they turned on: one mail for the four, not four.
	w.deliver()
	if n := len(w.box.Sent()); n != 0 {
		t.Fatalf("%d mails left before the quarter of an hour ended", n)
	}
	w.now = w.now.Add(16 * time.Minute)
	w.deliver()
	if sent := w.box.Sent(); len(sent) != 1 || sent[0].To[0] != muted[:8]+"@staff.example.com" || sent[0].Subject != "4 products are running low" {
		t.Fatalf("sent = %+v", sent)
	}
	// Tomorrow is a line of its own.
	w.now = w.now.Add(24 * time.Hour)
	w.bus.Publish(w.ctx, w.lowStock("p9", "Sugar"))
	if got := w.notices("low_stock")[keeper]; len(got) != 2 {
		t.Fatalf("notices = %+v", got)
	}
}

func TestLowStockFollowsTheCompanysChoiceOfRoles(t *testing.T) {
	w := noticesWorld(t)
	keeper, manager := w.member("inventory_manager"), w.member("manager")
	w.exec(`INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, 'inventory', 'low_stock_alert_roles', '["inventory_manager"]')`,
		uuid.NewString(), w.tenantID, w.companyID)
	w.bus.Publish(w.ctx, w.lowStock("p1", "Blue mug"))
	if got := w.notices("low_stock"); len(got[keeper]) != 1 || len(got[manager]) != 0 {
		t.Fatalf("notices = %+v", got)
	}
}

func (w *commsWorld) invoice(number, kind string, due time.Time) string {
	id, table, party, name := uuid.NewString(), "customers", "customer_id", "full_name"
	if kind == "purchase" {
		table, party, name = "vendors", "supplier_id", "name"
	}
	partyID := uuid.NewString()
	w.exec(`INSERT INTO `+table+` (id, tenant_id, company_id, `+name+`) VALUES ($1, $2, $3, 'Mona')`, partyID, w.tenantID, w.companyID)
	w.exec(`INSERT INTO invoices (id, tenant_id, company_id, invoice_number, invoice_type, status, total, amount_paid, balance_due, currency, due_at, customer_name, `+party+`)
		VALUES ($1, $2, $3, $4, $5, 'sent', 120, 0, 120, 'SAR', $6, 'Mona', $7)`, id, w.tenantID, w.companyID, number, kind, due, partyID)
	return id
}

func TestOverdueInvoiceIsToldOncePerDueDate(t *testing.T) {
	w := noticesWorld(t)
	manager, cashier := w.member("manager"), w.member("cashier")
	id := w.invoice("INV-1", "sales", w.now.AddDate(0, 0, -3))
	w.invoice("INV-2", "sales", w.now.AddDate(0, 0, 3))
	w.invoice("BILL-1", "purchase", w.now.AddDate(0, 0, -2))
	w.monitor()
	got := w.notices("overdue")
	if len(got[manager]) != 2 || len(got[cashier]) != 0 {
		t.Fatalf("notices = %+v", got)
	}
	titles := got[manager][0].Title + "|" + got[manager][1].Title
	if !strings.Contains(titles, "Invoice INV-1 is overdue") || !strings.Contains(titles, "Bill BILL-1 is overdue") {
		t.Fatalf("titles = %s", titles)
	}
	// The scan repeats every day while it is unpaid: that is not news.
	w.now = w.now.Add(48 * time.Hour)
	w.monitor()
	if got := w.notices("overdue")[manager]; len(got) != 2 {
		t.Fatalf("told again: %+v", got)
	}
	// A promise to pay on another day that also passed is.
	w.exec(`UPDATE invoices SET due_at = $2 WHERE id = $1`, id, w.now.AddDate(0, 0, -3))
	w.monitor()
	if got := w.notices("overdue")[manager]; len(got) != 3 {
		t.Fatalf("notices = %+v", got)
	}
}

func TestOverdueTaskTellsItsOwner(t *testing.T) {
	w := noticesWorld(t)
	owner, manager := w.member("manager"), w.member("manager")
	w.exec(`INSERT INTO tasks (id, tenant_id, company_id, title, status, due_at, assigned_to) VALUES ($1, $2, $3, 'Count the stock', 'open', $4, $5)`,
		uuid.NewString(), w.tenantID, w.companyID, w.now.AddDate(0, 0, -2), owner)
	w.monitor()
	w.monitor()
	if got := w.notices("task_overdue"); len(got[owner]) != 1 || len(got[manager]) != 0 || got[owner][0].Title != "Task overdue: Count the stock" {
		t.Fatalf("notices = %+v", got)
	}
}

// A company whose workflow already notifies on an event is not told twice; one
// that only opens a task on it still is.
func TestACompanyWorkflowReplacesTheNotice(t *testing.T) {
	w := noticesWorld(t)
	keeper := w.member("inventory_manager")
	workflow := func(step string) {
		w.exec(`INSERT INTO workflows (id, tenant_id, company_id, name, enabled, created_by, data) VALUES ($1, $2, $3, 'Low stock', true, $4,
			jsonb_build_object('nodes', jsonb_build_array(
				jsonb_build_object('type', 'receive-erp-event', 'inputs', jsonb_build_array(jsonb_build_object('name', 'eventName', 'value', 'stock.low'))),
				jsonb_build_object('type', $5::text))))`, uuid.NewString(), w.tenantID, w.companyID, keeper, step)
	}
	workflow("erp-create-task")
	w.bus.Publish(w.ctx, w.lowStock("p1", "Blue mug"))
	if got := w.notices("low_stock"); len(got[keeper]) != 1 {
		t.Fatalf("notices = %+v", got)
	}
	workflow("erp-send-notification")
	w.now = w.now.Add(2 * time.Minute)
	w.bus.Publish(w.ctx, w.lowStock("p2", "Red mug"))
	if got := w.notices("low_stock"); got[keeper][0].Title != "Blue mug is running low" {
		t.Fatalf("notices = %+v", got)
	}
}

// Leave decided outside the Approvals inbox, and approved leave taken back by
// somebody else, reach the employee once; their own cancellation does not.
func TestLeaveNewsReachesTheEmployee(t *testing.T) {
	w := noticesWorld(t)
	hr := hrservice.NewService(w.deps)
	account, employee, typeID := w.member("cashier"), uuid.NewString(), uuid.NewString()
	w.exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status) VALUES ($1, $2, $3, $4, 'Sami', 'active')`, employee, w.tenantID, w.companyID, account)
	w.exec(`INSERT INTO leave_types (id, tenant_id, company_id, name, days_per_year, is_paid) VALUES ($1, $2, $3, 'Annual', 21, true)`, typeID, w.tenantID, w.companyID)
	w.deps.Registry.Register(plugincaps.CapHRAccounts, hridentity.New(w.db))
	const managerUserID = "00000000-0000-4000-8000-000000000701"
	take := func(month time.Month) string {
		start := time.Date(w.now.Year()+1, month, 3, 0, 0, 0, 0, time.UTC)
		leave, err := hr.CreateLeaveRequest(w.scope(managerUserID), hrtypes.CreateLeaveRequest{EmployeeID: employee, LeaveTypeID: typeID, StartDate: start, EndDate: start.AddDate(0, 0, 6)})
		if err != nil {
			t.Fatal(err)
		}
		return leave.ID
	}
	id := take(time.March)
	closed := map[string]any{"entity_type": approvalchain.RecordLeaveRequest, "entity_id": id}
	if err := approvalchain.ApplyOutcome(w.scope(managerUserID), closed, approvalchain.StatusApproved); err != nil {
		t.Fatal(err)
	}
	// Decided through its approval request: that notice is approval.decided's.
	if got := w.notices("approval"); len(got[account]) != 0 {
		t.Fatalf("notices = %+v", got)
	}
	if _, err := hr.CancelLeaveRequest(w.scope(managerUserID), hrtypes.CancelLeaveRequest{ID: id}); err != nil {
		t.Fatal(err)
	}
	got := w.notices("approval")[account]
	if len(got) != 1 || got[0].Title != "Your leave was cancelled" || !strings.HasPrefix(got[0].Message, "Annual, 3 Mar ") {
		t.Fatalf("notices = %+v", got)
	}
	own := take(time.May)
	if _, err := hr.CancelLeaveRequest(w.scope(account), hrtypes.CancelLeaveRequest{ID: own}); err != nil {
		t.Fatal(err)
	}
	// Decided with no approval request, delivered twice.
	direct := events.Event{
		Type: events.LeaveRejected, TenantID: w.tenantID, CompanyID: w.companyID, EntityID: uuid.NewString(), ActorID: managerUserID, Timestamp: time.Now(),
		Payload: map[string]any{"employee_id": employee, "leave_type_name": "Annual", "start_date": "2027-06-01", "end_date": "2027-06-01"},
	}
	w.bus.Publish(w.ctx, direct)
	w.bus.Publish(w.ctx, direct)
	if got = w.notices("approval")[account]; len(got) != 2 || got[1].Title != "Your leave was rejected" || got[1].Message != "Annual, 1 Jun 2027." {
		t.Fatalf("notices = %+v", got)
	}
}

// The notices of one company never reach another's people.
func TestNoticesStayInTheirCompany(t *testing.T) {
	w := noticesWorld(t)
	other := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(w.ctx, t, w.db, w.tenantID, other, "IT Comms", "Other Shop")
	stranger := uuid.NewString()
	w.exec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, 'x', 'active')`, stranger, w.tenantID, stranger+"@example.com")
	w.exec(`INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_type, is_active, status) VALUES ($1, $2, $3, $4, 'manager', true, 'active')`,
		uuid.NewString(), w.tenantID, other, stranger)
	expired := w.member("inventory_manager")
	w.exec(`UPDATE user_roles SET expires_at = now() - interval '1 day' WHERE member_id = $1`, expired)
	left := w.member("inventory_manager")
	w.exec(`UPDATE workspace_members SET status = 'inactive' WHERE id = $1`, left)
	w.bus.Publish(w.ctx, w.lowStock("p1", "Blue mug"))
	w.must(http.MethodPost, "/entities/Ticket", map[string]any{"subject": "Slow", "priority": "urgent", "opened_at": time.Now().Add(-2 * time.Hour).Format(time.RFC3339)})
	w.monitor()
	if n := w.text(`SELECT count(*)::text FROM notifications WHERE tenant_id = $1`, w.tenantID); n != "0" {
		t.Fatalf("%s notices were written, want none", n)
	}
}
