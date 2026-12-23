//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	posmodule "github.com/LinearBits/linear-erp/internal/modules/pos"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	reservationsmodule "github.com/LinearBits/linear-erp/internal/modules/reservations"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// seatingRule answers reservations.seating_policy by the size of the party:
// eight and more sit 150 minutes and pay 15 each, others sit 60. source is
// "company" for a rule the company published, "platform" for the example.
type seatingRule struct{ source string }

func (r seatingRule) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key != "reservations.seating_policy" {
		return &runner.Result{}, nil
	}
	out := map[string]any{"turn_time_minutes": 60.0, "no_show_grace_minutes": 0.0, "require_deposit": false, "deposit_per_guest": 0.0}
	if size, _ := in["party_size"].(float64); size >= 8 {
		out = map[string]any{"turn_time_minutes": 150.0, "no_show_grace_minutes": 0.0, "require_deposit": true, "deposit_per_guest": 15.0}
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": r.source}}, nil
}
func (seatingRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (seatingRule) IsPublished(context.Context, string) (bool, error) { return true, nil }

// tableWorld is a restaurant with finance, tills, store credit and sales wired
// as the app wires them, one table and one known guest.
type tableWorld struct {
	*commsWorld
	table, guest, register, session string
}

func newTableWorld(t *testing.T, source string) *tableWorld {
	t.Helper()
	runner.Register(seatingRule{source: source})
	t.Cleanup(func() { runner.Register(nil) })
	var finance financeservice.Service
	w := &tableWorld{commsWorld: newCommsWorld(t, func(d pluginkit.ServiceDeps) pluginkit.Module {
		finance = financeservice.NewService(d, finrepo.NewRepository(d.DB))
		post := financemodule.NewFinancePostPort(finance, d.CRUD)
		d.Registry.Register(plugincaps.CapFinancePost, post)
		d.Registry.Register(plugincaps.CapJournalRequests, financemodule.NewJournalRequestsPort(post, d.CRUD, d.DB, d.TxMgr, nil))
		d.Registry.Register(plugincaps.CapPOSSessionOps, posmodule.NewSessionOpsPort(posservice.NewService(d, posrepo.NewRepository(d.DB))))
		d.Registry.Register(plugincaps.CapCustomerCredit, customersservice.NewService(d))
		d.Registry.Register(plugincaps.CapVisitDeposits, salesservice.NewService(d).(plugincaps.VisitDepositsPort))
		return reservationsmodule.NewModule(d)
	})}
	if _, err := finance.SeedChartOfAccounts(w.scope("it-comms-user"), financetypes.SeedChartOfAccountsRequest{}); err != nil {
		t.Fatalf("seed the chart of accounts: %v", err)
	}
	house := uuid.NewString()
	w.register, w.session, w.guest = uuid.NewString(), uuid.NewString(), uuid.NewString()
	w.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'House')`, house, w.tenantID, w.companyID)
	w.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Front', 'open')`, w.register, w.tenantID, w.companyID, house)
	w.exec(`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance) VALUES ($1, $2, $3, $4, $5, 'open', 0)`,
		w.session, w.tenantID, w.companyID, w.register, w.employee("Till"))
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $2, $3, 'Mona')`, w.guest, w.tenantID, w.companyID)
	w.table = w.must(http.MethodPost, "/entities/TableLayout", map[string]any{"name": "Long table", "seat_capacity": 12, "table_count": 1})["id"].(string)
	return w
}

func (w *tableWorld) at(days, hour, minute int) string {
	return w.inDays(days, hour).Add(time.Duration(minute) * time.Minute).Format(time.RFC3339)
}

func (w *tableWorld) book(size int, at string) map[string]any {
	w.t.Helper()
	return w.must(http.MethodPost, "/entities/Reservation", w.booking(size, at))
}

func (w *tableWorld) booking(size int, at string) map[string]any {
	return map[string]any{"name": "Mona", "table_layout_id": w.table, "party_size": size, "reservation_time": at, "customer_id": w.guest}
}

func (w *tableWorld) take(id string) map[string]any {
	w.t.Helper()
	return w.call("takeReservationDeposit", map[string]any{"id": id, "payment_method": "card", "idempotency_key": uuid.NewString()})
}

func (w *tableWorld) balance(code string) float64 {
	w.t.Helper()
	var out float64
	if err := w.db.QueryRow(w.ctx, `SELECT COALESCE(sum(l.debit - l.credit), 0)::float8 FROM transaction_ledgers l
		JOIN chart_of_accounts a ON a.id = l.account_id
		WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND a.account_code = $3`, w.tenantID, w.companyID, code).Scan(&out); err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *tableWorld) count(sql string, args ...any) int {
	w.t.Helper()
	var n int
	if err := w.db.QueryRow(w.ctx, sql, args...).Scan(&n); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// books checks card clearing, cash, what is owed to guests, and income.
func (w *tableWorld) books(step string, card, cash, owed, income float64) {
	w.t.Helper()
	if a, b, c, d := w.balance("1030"), w.balance("1000"), -w.balance("2360"), -w.balance("4000"); a != card || b != cash || c != owed || d != income {
		w.t.Fatalf("%s: card %v cash %v owed %v income %v, want %v %v %v %v", step, a, b, c, d, card, cash, owed, income)
	}
}

func (w *tableWorld) wantRefused(function string, body map[string]any, words string) {
	w.t.Helper()
	if got := w.refuse(http.MethodPost, "/functions/"+function, body); !strings.Contains(got, words) {
		w.t.Fatalf("%s refused with %s, want %q", function, got, words)
	}
}

// The time a party keeps its table comes from the company's rule: a party of
// two frees it after an hour, one of eight after two and a half.
func TestReservation_TurnTimeDecidesAvailability(t *testing.T) {
	w := newTableWorld(t, "company")
	w.book(2, w.at(3, 18, 0))
	w.book(8, w.at(3, 19, 0))
	for _, late := range []string{w.at(3, 20, 0), w.at(3, 21, 15)} {
		w.refuse(http.MethodPost, "/entities/Reservation", w.booking(2, late))
	}
	last := w.book(2, w.at(3, 21, 30))
	if last["turn_minutes"] != 60.0 {
		t.Fatalf("turn_minutes = %v", last["turn_minutes"])
	}
	// Eight would still sit there when the next party arrives.
	w.refuse(http.MethodPut, "/entities/Reservation/"+last["id"].(string), map[string]any{"reservation_time": w.at(3, 16, 30), "party_size": 8})
	w.must(http.MethodPut, "/entities/Reservation/"+last["id"].(string), map[string]any{"reservation_time": w.at(3, 17, 0)})
}

// The example rule every company starts with changes nothing: a table is held
// for two hours and no deposit is asked.
func TestReservation_ACompanyWithoutItsOwnRuleKeepsTwoHours(t *testing.T) {
	w := newTableWorld(t, "platform")
	first := w.book(8, w.at(3, 18, 0))
	if first["turn_minutes"] != nil || first["deposit_status"] != nil {
		t.Fatalf("reservation = %v", first)
	}
	w.refuse(http.MethodPost, "/entities/Reservation", w.booking(2, w.at(3, 19, 59)))
	w.book(2, w.at(3, 20, 0))
	w.call("confirmReservation", map[string]any{"id": first["id"]})
}

func TestReservation_DepositIsTakenBeforeConfirmingAndReturned(t *testing.T) {
	w := newTableWorld(t, "company")
	booked := w.must(http.MethodPost, "/entities/Reservation", func() map[string]any {
		body := w.booking(8, w.at(5, 19, 0))
		body["deposit_status"], body["deposit_amount"], body["turn_minutes"] = "waived", 1, 15
		return body
	}())
	id := booked["id"].(string)
	if booked["deposit_status"] != "due" || booked["deposit_amount"] != 120.0 || booked["turn_minutes"] != 150.0 {
		t.Fatalf("reservation = %v", booked)
	}
	w.wantRefused("confirmReservation", map[string]any{"id": id}, "deposit of 120.00")
	// A bigger party owes more while it has not paid.
	if got := w.must(http.MethodPut, "/entities/Reservation/"+id, map[string]any{"party_size": 10, "deposit_amount": 1}); got["deposit_amount"] != 150.0 {
		t.Fatalf("deposit after the party grew = %v", got["deposit_amount"])
	}
	key := uuid.NewString()
	req := map[string]any{"id": id, "payment_method": "card", "idempotency_key": key}
	if got := w.call("takeReservationDeposit", req); got["deposit_status"] != "held" {
		t.Fatalf("taken = %v", got)
	}
	w.call("takeReservationDeposit", req)
	w.wantRefused("takeReservationDeposit", map[string]any{"id": id, "payment_method": "card", "idempotency_key": "another"}, "already taken")
	w.books("held", 150, 0, 150, 0)
	if n := w.count(`SELECT count(*) FROM payments WHERE reference_id = $1 AND payment_type = 'visit_deposit' AND direction = 'in' AND customer_id = $2`, id, w.guest); n != 1 {
		t.Fatalf("%d deposit payments", n)
	}
	// What was agreed stays: the party shrinks, the money held does not.
	if got := w.must(http.MethodPut, "/entities/Reservation/"+id, map[string]any{"party_size": 9}); got["deposit_amount"] != 150.0 {
		t.Fatalf("held deposit moved to %v", got["deposit_amount"])
	}
	w.refuse(http.MethodPut, "/entities/Reservation/"+id, map[string]any{"customer_id": nil})
	w.call("confirmReservation", map[string]any{"id": id})
	w.wantRefused("settleReservationDeposit", map[string]any{"id": id, "outcome": "return", "payment_method": "card", "idempotency_key": "early"}, "still expected")
	w.refuse(http.MethodPost, "/entities/Reservation/"+id+"/archive", nil)

	w.call("cancelReservation", map[string]any{"id": id})
	if got := w.call("getReservationDeposit", map[string]any{"id": id}); got["outcome"] != "return" || got["paid_with"] != "card" || got["amount"] != 150.0 {
		t.Fatalf("deposit = %v", got)
	}
	w.wantRefused("settleReservationDeposit", map[string]any{"id": id, "outcome": "keep", "idempotency_key": "keep"}, "Say why")
	back := map[string]any{"id": id, "outcome": "return", "payment_method": "card", "idempotency_key": "back"}
	if got := w.call("settleReservationDeposit", back); got["deposit_status"] != "returned" {
		t.Fatalf("settled = %v", got)
	}
	w.call("settleReservationDeposit", back)
	w.books("returned", 0, 0, 0, 0)

	// Recorded by mistake: the money is held again.
	w.call("undoReservationDeposit", map[string]any{"id": id, "reason": "wrong table", "idempotency_key": "undo"})
	w.books("returned by mistake", 150, 0, 150, 0)
}

func TestReservation_LateCancelAndNoShowKeepTheDeposit(t *testing.T) {
	w := newTableWorld(t, "company")
	id := w.book(8, w.at(5, 19, 0))["id"].(string)
	w.take(id)
	w.now = w.inDays(5, 10)
	w.call("cancelReservation", map[string]any{"id": id})
	if got := w.call("getReservationDeposit", map[string]any{"id": id}); got["outcome"] != "keep" {
		t.Fatalf("a guest who cancelled nine hours before: %v", got)
	}
	keep := map[string]any{"id": id, "outcome": "keep", "idempotency_key": "keep"}
	w.call("settleReservationDeposit", keep)
	w.call("settleReservationDeposit", keep)
	w.books("kept", 120, 0, 0, 120)
	// Undone exactly, account by account, then returned after all.
	w.call("undoReservationDeposit", map[string]any{"id": id, "reason": "guest was ill", "idempotency_key": "undo"})
	w.books("no longer kept", 120, 0, 120, 0)
	w.wantRefused("settleReservationDeposit", map[string]any{"id": id, "outcome": "return", "payment_method": "card", "idempotency_key": "back"}, "Say why")
	w.call("settleReservationDeposit", map[string]any{"id": id, "outcome": "return", "reason": "guest was ill", "payment_method": "card", "idempotency_key": "back"})
	w.books("returned", 0, 0, 0, 0)

	// The company's own hours: cancelling two hours before is in time.
	w.setting("bookings", "deposit_return_hours", "2")
	early := w.book(8, w.at(5, 19, 0))["id"].(string)
	w.take(early)
	w.call("cancelReservation", map[string]any{"id": early})
	if got := w.call("getReservationDeposit", map[string]any{"id": early}); got["outcome"] != "return" {
		t.Fatalf("within the company's own hours: %v", got)
	}
}

// A guest who comes gets the deposit as store credit, which the till takes for
// the bill; what is owed to them does not change in the ledger.
func TestReservation_SeatingTurnsTheDepositIntoStoreCredit(t *testing.T) {
	w := newTableWorld(t, "company")
	id := w.book(8, w.at(1, 19, 0))["id"].(string)
	w.take(id)
	w.now = w.inDays(1, 20)
	seated := w.must(http.MethodPut, "/entities/Reservation/"+id, map[string]any{"status": "completed"})
	if seated["deposit_status"] != "used" {
		t.Fatalf("seated = %v", seated)
	}
	w.must(http.MethodPut, "/entities/Reservation/"+id, map[string]any{"description": "window side"})
	if credit := w.text(`SELECT store_credit_balance::numeric(18,2)::text FROM customers WHERE id = $1`, w.guest); credit != "120.00" {
		t.Fatalf("store credit = %s", credit)
	}
	w.books("used", 120, 0, 120, 0)
	w.wantRefused("undoReservationDeposit", map[string]any{"id": id, "reason": "x", "idempotency_key": "u"}, "no deposit action")
}

func TestReservation_DepositWaivedInWriting(t *testing.T) {
	w := newTableWorld(t, "company")
	id := w.book(8, w.at(5, 19, 0))["id"].(string)
	w.wantRefused("waiveReservationDeposit", map[string]any{"id": id}, "say why")
	w.call("waiveReservationDeposit", map[string]any{"id": id, "reason": "A regular"})
	w.call("confirmReservation", map[string]any{"id": id})
	w.wantRefused("takeReservationDeposit", map[string]any{"id": id, "payment_method": "card", "idempotency_key": "t"}, "already settled")
	if n := w.count(`SELECT count(*) FROM payments WHERE tenant_id = $1::uuid`, w.tenantID); n != 0 {
		t.Fatalf("%d payments", n)
	}
	unpaid := w.book(8, w.at(6, 19, 0))["id"].(string)
	if got := w.call("cancelReservation", map[string]any{"id": unpaid}); got["deposit_status"] != nil {
		t.Fatalf("a cancelled reservation still asks for a deposit: %v", got)
	}
}

// Cash goes through an open till, in and out.
func TestReservation_CashDepositMovesTheDrawer(t *testing.T) {
	w := newTableWorld(t, "company")
	id := w.book(8, w.at(5, 19, 0))["id"].(string)
	w.wantRefused("takeReservationDeposit", map[string]any{"id": id, "payment_method": "store_credit", "idempotency_key": "a"}, "cash, card or bank")
	cash := map[string]any{"id": id, "payment_method": "cash", "register_id": w.register, "session_id": w.session, "idempotency_key": "b"}
	w.call("takeReservationDeposit", cash)
	w.call("cancelReservation", map[string]any{"id": id})
	w.call("settleReservationDeposit", map[string]any{"id": id, "outcome": "return", "payment_method": "cash", "register_id": w.register, "session_id": w.session, "idempotency_key": "c"})
	got := w.text(`SELECT string_agg(movement_type || ' ' || amount::numeric(18,2)::text, ', ' ORDER BY created_at) FROM cash_movements WHERE session_id = $1`, w.session)
	if got != "pay_in 120.00, refund 120.00" && got != "pay_in 120.00, refund -120.00" {
		t.Fatalf("drawer = %s", got)
	}
	w.books("cash in and out", 0, 0, 0, 0)
}

// Who runs the floor takes deposits and cancels, but gives money back only when
// their role may refund: undoing a deposit pays it out as returning it does.
func TestReservation_MoneyGoesBackByWhoMayRefund(t *testing.T) {
	w := newTableWorld(t, "company")
	id := w.book(8, w.at(5, 19, 0))["id"].(string)
	w.take(id)
	as := func(role, function string, body map[string]any) *httptest.ResponseRecorder {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/functions/"+function, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		testutil.NewIntegrationScopeMiddleware(w.tenantID, w.companyID, "it-comms-user", role)(w.api).ServeHTTP(rec, req)
		return rec
	}
	undo := map[string]any{"id": id, "reason": "Wrong guest", "idempotency_key": "undo"}
	back := map[string]any{"id": id, "outcome": "return", "payment_method": "card", "idempotency_key": "back"}
	for _, function := range []string{"undoReservationDeposit", "settleReservationDeposit"} {
		body := undo
		if function == "settleReservationDeposit" {
			body = back
			w.call("cancelReservation", map[string]any{"id": id})
		}
		if rec := as("inventory_manager", function, body); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "may not give money back") {
			t.Fatalf("%s without the refund right: %d %s", function, rec.Code, rec.Body)
		}
	}
	w.books("nothing went back", 120, 0, 120, 0)
	if rec := as("manager", "settleReservationDeposit", back); rec.Code != http.StatusOK {
		t.Fatalf("a manager: %d %s", rec.Code, rec.Body)
	}
	w.books("a manager gave it back", 0, 0, 0, 0)
}

// Two members of staff take the same deposit at the same moment: the guest
// pays once.
func TestReservation_TwoTakeTheDepositAtOnce(t *testing.T) {
	w := newTableWorld(t, "company")
	id := w.book(8, w.at(5, 19, 0))["id"].(string)
	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = w.send(http.MethodPost, "/functions/takeReservationDeposit", map[string]any{"id": id, "payment_method": "card", "idempotency_key": uuid.NewString()}).Code
		}()
	}
	wg.Wait()
	taken := 0
	for _, code := range codes {
		if code < 300 {
			taken++
		} else if code != http.StatusConflict {
			t.Fatalf("codes = %v", codes)
		}
	}
	if taken != 1 {
		t.Fatalf("%d of %d took it", taken, len(codes))
	}
	w.books("taken once", 120, 0, 120, 0)
}

func TestReservation_DepositIsTheWorkspacesOwn(t *testing.T) {
	w := newTableWorld(t, "company")
	id := w.book(8, w.at(5, 19, 0))["id"].(string)
	for _, function := range []string{"getReservationDeposit", "takeReservationDeposit", "waiveReservationDeposit"} {
		body := map[string]any{"id": id}
		if function == "takeReservationDeposit" {
			body["payment_method"], body["idempotency_key"] = "card", "k"
		}
		if function == "waiveReservationDeposit" {
			body["reason"] = "x"
		}
		if rec := w.sendAs("someone", uuid.NewString(), http.MethodPost, "/functions/"+function, body); rec.Code != http.StatusNotFound {
			t.Fatalf("%s from another company: %d %s", function, rec.Code, rec.Body.String())
		}
	}
	// Somebody who may not change reservations cannot take money for one.
	viewer := w.member("viewer")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/functions/takeReservationDeposit", strings.NewReader(`{"id":"`+id+`","payment_method":"card","idempotency_key":"v"}`))
	req.Header.Set("Content-Type", "application/json")
	testutil.NewIntegrationScopeMiddleware(w.tenantID, w.companyID, viewer, "viewer")(w.api).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer: %d %s", rec.Code, rec.Body.String())
	}
	w.books("nothing taken", 0, 0, 0, 0)
}
