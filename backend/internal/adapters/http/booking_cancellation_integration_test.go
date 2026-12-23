//go:build integration

package http_test

import (
	"context"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/bookings"
	bookingsservice "github.com/LinearBits/linear-erp/internal/modules/bookings/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	inventorymodule "github.com/LinearBits/linear-erp/internal/modules/inventory"
	inventoryservice "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// cancellationRule keeps 25 and gives 40 percent back within a day of the
// booking, and asks nothing before that or of the company itself. source is
// "company" for a rule the company published, "platform" for the example.
type cancellationRule struct {
	source    string
	returnFee float64 // the store's return rule keeps this part of a till sale
}

func (r cancellationRule) Execute(_ context.Context, key string, in map[string]any, _ string) (*runner.Result, error) {
	if key == "pos.return.policy" && r.returnFee > 0 {
		return &runner.Result{Output: map[string]any{"allowed": true, "restocking_fee_pct": r.returnFee}}, nil
	}
	if key != "bookings.cancellation_policy" {
		return nil, nil
	}
	out := map[string]any{"allowed": true, "refund_percent": 100.0, "cancellation_fee": 0.0}
	if hours, _ := in["hours_before_start"].(float64); hours < 24 && in["cancelled_by_staff"] != true {
		out = map[string]any{"allowed": true, "refund_percent": 40.0, "cancellation_fee": 25.0}
	}
	return &runner.Result{Output: out, Trace: map[string]any{"source": r.source}}, nil
}
func (cancellationRule) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (cancellationRule) IsPublished(context.Context, string) (bool, error) { return true, nil }

type cancellationFlow struct {
	*serviceBilling
	guest, service string
}

func newCancellationFlow(t *testing.T, source string) *cancellationFlow {
	t.Helper()
	runner.Register(cancellationRule{source: source})
	t.Cleanup(func() { runner.Register(nil) })
	f := &cancellationFlow{serviceBilling: newServiceBilling(t)}
	f.deps.Registry.Register(plugincaps.CapBookingRefunds, plugincaps.BookingRefundsPort(f.sales))
	module := bookings.NewModule(f.deps)
	module.RegisterRoutes(chi.NewRouter())
	f.guest = f.create("Customer", map[string]any{"full_name": "Mona"})
	f.service = f.create("BookingService", map[string]any{"name": "Colour", "price": 100, "duration_minutes": 60, "status": "active"})
	return f
}

func (f *cancellationFlow) booking(in time.Duration) string {
	start := time.Now().UTC().Add(in)
	return f.create("Appointment", map[string]any{
		"name": "Colour", "status": "confirmed", "customer_id": f.guest, "service_id": f.service,
		"appointment_start": start.Format(time.RFC3339), "appointment_end": start.Add(time.Hour).Format(time.RFC3339),
	})
}

func (f *cancellationFlow) post(fn string, body map[string]any) map[string]any {
	f.t.Helper()
	handler := f.handler("bookings", func(reg *functions.Registry) { bookingsservice.RegisterFunctions(reg, f.bookings) })
	return decodeFunctionData(f.t, doFunctionPostIT(f.t, handler, "/"+fn, body), fn)
}

func (f *cancellationFlow) settle(id, outcome, reason string) (*bookingsservice.Cancellation, error) {
	return f.bookings.SettleCancellation(f.scope, bookingsservice.SettleCancellationRequest{ID: id, Outcome: outcome, Reason: reason})
}

func (f *cancellationFlow) stored(step, id, status, by string) map[string]any {
	f.t.Helper()
	row := f.get("Appointment", id)
	if got := conv.AsString(row["cancellation_status"]); got != status || conv.AsString(row["cancellation_settled_by"]) != by {
		f.t.Fatalf("%s: cancellation is %q by %v, want %q by %q", step, got, row["cancellation_settled_by"], status, by)
	}
	return row
}

func (f *cancellationFlow) ledger(step string, want map[string]float64) {
	f.t.Helper()
	for code, amount := range want {
		if got := f.posted(code); math.Abs(got-amount) > 0.005 {
			f.t.Fatalf("%s: account %s holds %.2f, want %.2f", step, code, got, amount)
		}
	}
	assertCompanyJournalsBalance(context.Background(), f.t, f.pool, f.tenantID, f.companyID)
}

func (f *cancellationFlow) void(id string) {
	f.t.Helper()
	_, err := f.finance.Invoices().Update(f.scope, id, map[string]any{"status": "voided"})
	f.must("void the document", err)
}

// A company that never wrote a rule of its own cancels as it always did: the
// example rule charges nothing.
func TestBookingCancellation_ExampleRuleAsksNothing(t *testing.T) {
	f := newCancellationFlow(t, "platform")
	id := f.booking(2 * time.Hour)
	f.post("cancelBooking", map[string]any{"id": id, "reason": "ill"})
	row := f.stored("cancelled", id, "", "")
	if row["status"] != "cancelled" || row["cancellation_fee"] != nil {
		t.Fatalf("booking = %v", row)
	}
	if _, err := f.settle(id, "apply", ""); err == nil {
		t.Fatal("charged a fee nobody asked for")
	}
	if n := f.count(`invoices WHERE true`); n != 0 {
		t.Fatalf("%d invoices raised", n)
	}
}

// The fee of a booking nobody billed becomes one invoice, however often and by
// however many it is asked for; voiding it opens the decision again.
func TestBookingCancellation_FeeInvoice(t *testing.T) {
	f := newCancellationFlow(t, "company")
	early, ours, id := f.booking(72*time.Hour), f.booking(2*time.Hour), f.booking(3*time.Hour)
	f.post("cancelBooking", map[string]any{"id": early})
	f.stored("cancelled in time", early, "", "")
	f.post("cancelBooking", map[string]any{"id": ours, "cancelled_by": "staff"})
	f.stored("cancelled by us", ours, "", "")

	f.post("cancelBooking", map[string]any{"id": id, "reason": "ill"})
	f.stored("cancelled late", id, "open", "")
	due := f.post("getBookingCancellation", map[string]any{"id": id})
	if due["way"] != "fee_invoice" || due["keep"] != 25.0 || due["give_back"] != 0.0 {
		t.Fatalf("due = %v", due)
	}
	for _, price := range []float64{100, 24} {
		if _, err := f.finance.Invoices().Create(f.scope, map[string]any{
			"invoice_type": "sales", "status": "sent", "customer_id": f.guest,
			"items": []any{map[string]any{"description": "Colour", "appointment_id": id, "quantity": 1, "unit_price": price}},
		}); err == nil {
			t.Fatalf("billed %v for a cancelled booking with a fee of 25", price)
		}
	}

	var wait sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wait.Go(func() { _, errs[i] = f.settle(id, "apply", "") })
	}
	wait.Wait()
	for _, err := range errs {
		f.must("charge the fee", err)
	}
	row := f.stored("charged", id, "settled", "fee_invoice")
	invoice := conv.AsString(row["invoice_id"])
	if n := f.count(`invoices WHERE true`); n != 1 || invoice == "" || conv.AsString(row["cancellation_document_id"]) != invoice {
		t.Fatalf("%d invoices, booking on %q", n, invoice)
	}
	if doc := f.get("Invoice", invoice); conv.ToFloat64(doc["total"]) != 25 || doc["status"] != "sent" {
		t.Fatalf("fee invoice = %v %v", doc["status"], doc["total"])
	}
	f.ledger("charged", map[string]float64{"1100": 25, "4000": -25})
	settled := f.post("getBookingCancellation", map[string]any{"id": id})
	if settled["settled_number"] == "" || settled["keep"] != 25.0 || settled["way"] != nil {
		t.Fatalf("settled = %v", settled)
	}

	f.void(invoice)
	if row = f.stored("voided", id, "open", ""); row["invoice_id"] != nil || row["billed_at"] != nil {
		t.Fatalf("booking still on the voided invoice: %v", row["invoice_id"])
	}
	f.ledger("voided", map[string]float64{"1100": 0, "4000": 0})
	again, err := f.settle(id, "apply", "")
	f.must("charge again", err)
	if again.SettledID == invoice || again.SettledID == "" {
		t.Fatalf("charged on %q", again.SettledID)
	}
	note := f.credit(again.SettledID, 25)
	f.stored("fee credited", id, "waived", "fee_invoice")
	f.void(note)
	f.stored("credit voided", id, "settled", "fee_invoice")
}

func (f *cancellationFlow) credit(invoiceID string, amount float64) string {
	f.t.Helper()
	note, err := f.finance.Invoices().Create(f.scope, map[string]any{
		"invoice_type": "credit_note", "status": "sent", "customer_id": f.guest, "credited_invoice_id": invoiceID,
		"items": []any{map[string]any{"description": "Given back", "quantity": 1, "unit_price": amount, "credited_invoice_line": 0}},
	})
	f.must("credit the line", err)
	return conv.AsString(note["id"])
}

// bill invoices a booking before its day.
func (f *cancellationFlow) bill(id string) string {
	f.t.Helper()
	invoice, err := f.finance.Invoices().Create(f.scope, map[string]any{
		"invoice_type": "sales", "status": "sent", "customer_id": f.guest,
		"items": []any{map[string]any{"description": "Colour", "appointment_id": id, "quantity": 1, "unit_price": 100}},
	})
	f.must("bill the booking", err)
	return conv.AsString(invoice["id"])
}

// A booking already on an invoice gives back what the rule says on one credit
// note, and undoing that note opens the decision again.
func TestBookingCancellation_BilledGivesBackTheRest(t *testing.T) {
	f := newCancellationFlow(t, "company")
	id := f.booking(3 * time.Hour)
	invoice := f.bill(id)
	f.post("cancelBooking", map[string]any{"id": id})
	due := f.post("getBookingCancellation", map[string]any{"id": id})
	if due["way"] != "credit_note" || due["billed"] != 100.0 || due["keep"] != 60.0 || due["give_back"] != 40.0 || due["document_number"] == nil {
		t.Fatalf("due = %v", due)
	}
	var wait sync.WaitGroup
	errs := make([]error, 3)
	for i := range errs {
		wait.Go(func() { _, errs[i] = f.settle(id, "apply", "") })
	}
	wait.Wait()
	for _, err := range errs {
		f.must("give back", err)
	}
	row := f.stored("given back", id, "settled", "credit_note")
	if conv.AsString(row["invoice_id"]) != invoice {
		t.Fatalf("booking left its invoice: %v", row["invoice_id"])
	}
	f.ledger("given back", map[string]float64{"1100": 60, "4000": -100, "4300": 40})
	if done := f.post("getBookingCancellation", map[string]any{"id": id}); done["give_back"] != 40.0 || done["keep"] != 60.0 {
		t.Fatalf("done = %v", done)
	}
	if n := f.count(`invoices WHERE invoice_type = 'credit_note'`); n != 1 {
		t.Fatalf("%d credit notes", n)
	}

	// Someone gives 10 more back by hand and takes that back: what the rule
	// keeps is still covered, so nothing more goes out.
	extra := f.credit(invoice, 10)
	f.stored("more given back", id, "settled", "credit_note")
	f.void(extra)
	f.stored("extra voided", id, "open", "")
	if left := f.post("getBookingCancellation", map[string]any{"id": id}); left["give_back"] != 0.0 || left["keep"] != 60.0 {
		t.Fatalf("after the extra note = %v", left)
	}
	_, err := f.settle(id, "apply", "")
	f.must("settle with nothing left", err)
	f.ledger("nothing more", map[string]float64{"1100": 60, "4300": 40})

	f.void(conv.AsString(row["cancellation_document_id"]))
	f.stored("credit note voided", id, "open", "")
	f.ledger("credit note voided", map[string]float64{"1100": 100, "4000": -100, "4300": 0})
	all, err := f.settle(id, "forgive", "loyal customer")
	f.must("forgive", err)
	if all.GiveBack != 100 || all.Keep != 0 || all.Note != "loyal customer" {
		t.Fatalf("forgiven = %+v", all)
	}
	f.ledger("forgiven", map[string]float64{"1100": 0, "4000": -100, "4300": 100})

	// Voiding the whole invoice leaves the fee still to decide.
	other := f.booking(3 * time.Hour)
	paper := f.bill(other)
	f.post("cancelBooking", map[string]any{"id": other})
	f.void(paper)
	f.stored("invoice voided", other, "open", "")
	if left := f.post("getBookingCancellation", map[string]any{"id": other}); left["way"] != "fee_invoice" || left["keep"] != 25.0 {
		t.Fatalf("after the void = %v", left)
	}
}

// What a customer already paid beyond the fee is owed back to them once the
// credit note is out, and finance pays it back from the bank.
func TestBookingCancellation_PaidInvoiceIsRefunded(t *testing.T) {
	f := newCancellationFlow(t, "company")
	id := f.booking(3 * time.Hour)
	invoice := f.bill(id)
	_, err := f.finance.Payments().Create(f.scope, map[string]any{
		"payment_type": "receipt", "customer_id": f.guest, "status": "completed", "amount": 100.0,
		"payment_method": "bank_transfer", "paid_at": time.Now().UTC().Format(time.RFC3339), "payment_number": "PAY-" + id[:8],
	})
	f.must("take the money", err)
	if doc := f.get("Invoice", invoice); doc["status"] != "paid" {
		t.Fatalf("invoice is %v after its payment", doc["status"])
	}
	f.ledger("paid", map[string]float64{"1010": 100, "1100": 0})
	f.post("cancelBooking", map[string]any{"id": id})
	done, err := f.settle(id, "apply", "")
	f.must("give back", err)
	f.ledger("credited", map[string]float64{"1010": 100, "1100": -40})
	var bank string
	f.must("bank", f.pool.QueryRow(context.Background(), `SELECT id FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2 AND account_code = '1010'`, f.tenantID, f.companyID).Scan(&bank))
	_, err = f.finance.RefundCredit(f.scope, financetypes.RefundCreditRequest{
		Side: "receivable", PartyID: f.guest, Amount: done.GiveBack, PaymentAccountID: bank, IdempotencyKey: "rf-" + id, SourceIDs: []string{done.SettledID},
	})
	f.must("pay it back", err)
	f.ledger("refunded", map[string]float64{"1010": 60, "1100": 0, "4000": -100, "4300": 40})
}

// Staff can let a fee go and take that back, but not without saying why, and
// not once a document settled it.
func TestBookingCancellation_LetGoAndReopen(t *testing.T) {
	f := newCancellationFlow(t, "company")
	id := f.booking(3 * time.Hour)
	f.post("cancelBooking", map[string]any{"id": id})
	if _, err := f.settle(id, "forgive", " "); err == nil {
		t.Fatal("let a fee go without a reason")
	}
	_, err := f.settle(id, "forgive", "first time")
	f.must("let go", err)
	f.stored("let go", id, "waived", "")
	if _, err := f.settle(id, "apply", ""); !apperr.IsConflict(err) {
		t.Fatalf("charged a fee that was let go: %v", err)
	}
	_, err = f.settle(id, "reopen", "was not the first time")
	f.must("reopen", err)
	f.stored("reopened", id, "open", "")
	_, err = f.settle(id, "apply", "")
	f.must("charge", err)
	if _, err := f.settle(id, "reopen", "again"); !apperr.IsConflict(err) {
		t.Fatalf("reopened a fee that has an invoice: %v", err)
	}
	if n := f.count(`invoices WHERE true`); n != 1 {
		t.Fatalf("%d invoices", n)
	}
}

type noInvoices struct{ permissiveIntegrationAuthPort }

func (noInvoices) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "invoice" {
		return apperr.Forbidden("no invoices")
	}
	return nil
}

// Someone who may not raise invoices charges no fee, and another company sees
// neither the booking nor its fee.
func TestBookingCancellation_WhoMay(t *testing.T) {
	f := newCancellationFlow(t, "company")
	id := f.booking(3 * time.Hour)
	f.post("cancelBooking", map[string]any{"id": id})
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: uuid.NewString(), CompanyID: uuid.NewString(), UserID: "it-other", Role: "tenant_admin"})
	if _, err := f.bookings.GetCancellation(other, bookingsservice.CancellationRequest{ID: id}); err == nil {
		t.Fatal("another company read the fee")
	}
	if _, err := f.bookings.SettleCancellation(other, bookingsservice.SettleCancellationRequest{ID: id, Outcome: "apply"}); err == nil {
		t.Fatal("another company charged the fee")
	}
	clerk := f.deps
	clerk.Registry = newIntegrationRegistryAs(f.port, noInvoices{})
	if _, err := bookingsservice.New(clerk).SettleCancellation(f.scope, bookingsservice.SettleCancellationRequest{ID: id, Outcome: "apply"}); !apperr.IsForbidden(err) {
		t.Fatalf("charged without the right to invoice: %v", err)
	}
	f.stored("refused", id, "open", "")
}

// tillPerson is who stands at the till: a supervisor, or a cashier who may
// make no exception to the return rule.
type tillPerson struct {
	permissiveIntegrationAuthPort
	cashier bool
}

func (p *tillPerson) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: !p.cashier}
}

// A booking paid at the till gives its money back out of the open drawer and
// keeps the rest, once.
func TestBookingCancellation_PaidAtTheTill(t *testing.T) {
	f := newCancellationFlow(t, "company")
	reg := f.deps.Registry
	invSvc := inventoryservice.NewService(f.deps)
	reg.Register(plugincaps.CapInventoryStock, inventorymodule.NewStockPort(invSvc))
	reg.Register(plugincaps.CapPOSLookup, integrationPOSLookup(f.pool, f.port))
	reg.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	reg.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(f.port, f.pool))
	reg.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	reg.Register(plugincaps.CapPOSSessionOps, &returnCashOps{})
	counter := f.deps
	who := &tillPerson{}
	counter.Registry = newIntegrationRegistryAs(f.port, who)
	counter.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(f.port, f.pool))
	counter.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	reg.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(counter))
	house := f.create("Warehouse", map[string]any{"name": "Salon"})
	till := f.create("Register", map[string]any{"name": "Front", "warehouse_id": house, "status": "open"})
	cashier := f.create("Employee", map[string]any{"full_name": "Till"})
	session := f.create("CashierSession", map[string]any{"register_id": till, "cashier_id": cashier, "status": "open", "opening_balance": 0})
	product := f.create("Product", map[string]any{"name": "Colour", "sku": "COL-" + uuid.NewString()[:8], "price": 100, "track_inventory": false})
	f.set("BookingService", f.service, map[string]any{"product_id": product})
	id := f.booking(3 * time.Hour)
	hundred := decimal.NewFromInt(100)
	sale, err := f.sales.ProcessSaleTransaction(f.scope, salestypes.ProcessSaleRequest{
		SessionID: session, TenantID: f.tenantID, CompanyID: f.companyID, IdempotencyKey: uuid.NewString(),
		CustomerID: f.guest, RegisterID: till, WarehouseID: house,
		Items:         []salestypes.ProcessSaleItem{{ProductID: product, Quantity: 1, UnitPrice: hundred, LineTotal: hundred, AppointmentID: id}},
		PaymentMethod: "cash", Subtotal: hundred, Total: hundred, AmountReceived: hundred,
	})
	f.must("sell the booking", err)
	f.post("cancelBooking", map[string]any{"id": id})
	due := f.post("getBookingCancellation", map[string]any{"id": id})
	if due["way"] != "sale_return" || due["keep"] != 60.0 || due["give_back"] != 40.0 {
		t.Fatalf("due = %v", due)
	}
	if _, err := f.settle(id, "apply", ""); err == nil || !strings.Contains(err.Error(), "register") {
		t.Fatalf("cash came out of no drawer: %v", err)
	}
	f.stored("refused", id, "open", "")
	// A cashier may not go below what the store's return rule keeps.
	who.cashier = true
	runner.Register(cancellationRule{source: "company", returnFee: 90})
	if _, err := f.bookings.SettleCancellation(f.scope, bookingsservice.SettleCancellationRequest{ID: id, Outcome: "apply", RegisterID: till, SessionID: session}); err == nil || !strings.Contains(err.Error(), "return rule keeps more") {
		t.Fatalf("gave back less than the cancellation rule says: %v", err)
	}
	f.ledger("refused", map[string]float64{"1000": 100})
	who.cashier = false
	for range 2 {
		f.post("settleBookingCancellation", map[string]any{"id": id, "outcome": "apply", "register_id": till, "session_id": session})
	}
	row := f.stored("given back", id, "settled", "sale_return")
	if conv.AsString(row["sale_id"]) != sale.SaleID {
		t.Fatalf("booking left its sale: %v", row["sale_id"])
	}
	back := f.get("Return", conv.AsString(row["cancellation_document_id"]))
	if conv.ToFloat64(back["total"]) != 40 || conv.ToFloat64(back["restocking_fee"]) != 60 {
		t.Fatalf("return = %v fee %v", back["total"], back["restocking_fee"])
	}
	if n := f.count(`returns WHERE true`); n != 1 {
		t.Fatalf("%d returns", n)
	}
	f.ledger("given back", map[string]float64{"1000": 60})
	if done := f.post("getBookingCancellation", map[string]any{"id": id}); done["settled_number"] == nil || done["give_back"] != 40.0 || done["keep"] != 60.0 {
		t.Fatalf("done = %v", done)
	}
}

// Something off the price of a booking billed before its day leaves it billed:
// completing it does not charge the customer a second time.
func TestBookingStaysBilledAfterAPartCredit(t *testing.T) {
	f := newCancellationFlow(t, "company")
	id := f.booking(-2 * time.Hour)
	invoice := f.bill(id)
	part := f.credit(invoice, 10)
	f.post("completeBooking", map[string]any{"id": id})
	if n := f.count(`invoices WHERE invoice_type = 'sales'`); n != 1 {
		t.Fatalf("%d invoices for one booking", n)
	}
	rest := f.credit(invoice, 90)
	if got := f.get("Appointment", id)["invoice_id"]; got != nil {
		t.Fatalf("all of it was credited, and the booking is still billed on %v", got)
	}
	f.void(part)
	if got := f.get("Appointment", id)["invoice_id"]; conv.AsString(got) != invoice {
		t.Fatalf("10 of it stands again, and the booking is billed on %v", got)
	}
	f.void(rest)
	f.ledger("charged once", map[string]float64{"1100": 100, "4000": -100})
}
