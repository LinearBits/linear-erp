//go:build integration

package http_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	membershipsservice "github.com/LinearBits/linear-erp/internal/modules/memberships/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/stockpost"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An app that is switched off takes on nothing new. What it did before still
// follows its documents: an undo that is skipped never comes back.

func appSwitch(app string, off *bool) func(context.Context, string, string) (bool, error) {
	return func(_ context.Context, _, id string) (bool, error) { return id != app || !*off, nil }
}

// capabilitiesOff makes capabilities answer as when the app behind them is
// switched off, until the test ends.
func capabilitiesOff(t *testing.T, off ...string) {
	t.Helper()
	host, err := pluginkit.NewHost(nil)
	require.NoError(t, err)
	host.SetEnablementGate(func(_ context.Context, capability string) error {
		if slices.Contains(off, capability) {
			return pluginkit.ErrProviderDisabled
		}
		return nil
	})
	before := pluginkit.ActiveHost()
	pluginkit.SetActiveHost(host)
	t.Cleanup(func() { pluginkit.SetActiveHost(before) })
}

func subscribeModule(t *testing.T, id string, deps pluginkit.ServiceDeps, bus *events.Bus) {
	t.Helper()
	for _, np := range pluginkit.GetNamedRegisteredProviders() {
		if np.ID == id {
			np.Provider(deps, noModuleServices{}).(interface{ RegisterSubscribers(*events.Bus) }).RegisterSubscribers(bus)
			return
		}
	}
	t.Fatalf("no module %s", id)
}

func TestCommissionsOffStillTakeBackWhatADocumentUndoes(t *testing.T) {
	f := newCommissionFlow(t)
	f.rule(map[string]any{"rate_percent": 5, "earn_on": "issued"})
	paid, open := f.invoice(30, nil), f.invoice(20, nil)
	f.want("issued", paid, "invoice pending 15")
	f.settle(paid, true)
	sale := uuid.NewString()
	saleEvent := func(kind events.Type, id string) {
		t.Helper()
		ok, _ := f.bus.PublishSkipping(f.ctx, events.Event{
			Type: kind, TenantID: f.tenantID, CompanyID: f.companyID, EntityID: id, Timestamp: time.Now(),
			Payload: map[string]any{"checkout": true, "employee_id": f.seller, "net_amount": 100.0},
		}, nil)
		require.True(t, ok, "%s", kind)
	}
	register := uuid.NewString()
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := f.db.Exec(f.ctx, sql, args...)
		f.must("seed", err)
	}
	exec(`INSERT INTO registers (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Till', 'open')`, register, f.tenantID, f.companyID)
	ring := func(id string) {
		t.Helper()
		exec(`INSERT INTO sales (id, tenant_id, company_id, register_id, status, total) VALUES ($1, $2, $3, $4, 'completed', 100)`, id, f.tenantID, f.companyID, register)
		saleEvent(events.SaleCreated, id)
	}
	ring(sale)
	saleEntries := func(id string) (n int, status string) {
		f.must("sale entries", f.db.QueryRow(f.ctx, `SELECT count(*), COALESCE(max(status), '') FROM commission_entries WHERE sale_id = $1`, id).Scan(&n, &status))
		return n, status
	}
	n, status := saleEntries(sale)
	require.Equal(t, []any{1, "pending"}, []any{n, status})

	f.off = true
	f.credit(paid, 10)
	f.want("credited while the app is off", paid, "invoice paid 15", "credit_clawback pending -5")
	f.status(open, "cancelled")
	f.want("cancelled while the app is off", open, "invoice voided 10")
	saleEvent(events.SaleVoided, sale)
	n, status = saleEntries(sale)
	require.Equal(t, []any{1, "voided"}, []any{n, status}, "a voided sale")

	fresh, freshSale := f.invoice(10, nil), uuid.NewString()
	f.want("an invoice issued while the app is off earns nothing", fresh)
	ring(freshSale)
	n, _ = saleEntries(freshSale)
	require.Zero(t, n, "a sale made while the app is off")
}

func TestLoyaltyOffStillTakesBackThePointsOfAReturnAndAVoid(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	f := newLoyaltyExtensionIT(ctx, t)
	f.program(ctx, t, f.tenantID, f.companyID, "active", 0, false)
	customer := f.addCustomer(t, "Returns while loyalty is off")
	register := uuid.NewString()
	f.exec(ctx, t, `INSERT INTO registers (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Till', 'open')`, register, f.tenantID, f.companyID)
	sell := func() string {
		t.Helper()
		sale := uuid.NewString()
		f.exec(ctx, t, `INSERT INTO sales (id, tenant_id, company_id, register_id, customer_id, status, subtotal, total, tax, payment_method, sale_date, items)
			VALUES ($1, $2, $3, $4, $5, 'completed', 100, 100, 0, 'cash', now(), '[{"product_id": "tea", "quantity": 5}]')`,
			sale, f.tenantID, f.companyID, register, customer)
		ok, _ := f.bus.PublishSkipping(ctx, events.Event{Type: events.SaleCreated, TenantID: f.tenantID, CompanyID: f.companyID, EntityID: sale,
			Payload: map[string]any{"checkout": true, "customer_id": customer, "net_amount": 100.0, "payment_method": "cash"}}, nil)
		require.True(t, ok)
		return sale
	}
	sale, voided := sell(), sell()
	f.wantHeld(ctx, t, customer, 200, 2)

	f.loyaltyOn.Store(false)
	ret := uuid.NewString()
	f.exec(ctx, t, `INSERT INTO returns (id, tenant_id, company_id, sale_id, customer_id, status, total, tax, subtotal, restocking_fee, returned_at, return_date, items)
		VALUES ($1, $2, $3, $4, $5, 'completed', 40, 0, 40, 0, now(), now(), '[{"product_id": "tea", "quantity_returned": 2}]')`,
		ret, f.tenantID, f.companyID, sale, customer)
	ok, _ := f.bus.PublishSkipping(ctx, events.Event{Type: events.ReturnCompleted, TenantID: f.tenantID, CompanyID: f.companyID, EntityID: ret,
		Payload: map[string]any{"return_id": ret}}, nil)
	require.True(t, ok)
	f.wantHeld(ctx, t, customer, 160, 3)
	for range 2 {
		ok, _ = f.bus.PublishSkipping(ctx, events.Event{Type: events.SaleVoided, TenantID: f.tenantID, CompanyID: f.companyID, EntityID: voided,
			Payload: map[string]any{"customer_id": customer}}, nil)
		require.True(t, ok)
	}
	f.wantHeld(ctx, t, customer, 60, 4)
	sell()
	f.wantHeld(ctx, t, customer, 60, 4)
}

func TestInventoryOffStillPutsBackWhatADocumentUndoes(t *testing.T) {
	off, outbox := false, &heldOutbox{}
	enabled := appSwitch("inventory", &off)
	f := newTradeFixture(t, "Stock off", func(deps *pluginkit.ServiceDeps) {
		deps.Outbox, deps.PluginEnabled = outbox, enabled
	})
	bus := events.NewBus()
	subscribeModule(t, "inventory", f.deps, bus)
	bolt := f.product("bolt", 4, 100, nil)
	outbox.take()
	onHand := func() (v float64) {
		f.must("on hand", f.db.QueryRow(f.ctx, `SELECT quantity_on_hand::float8 FROM stock_levels WHERE product_id = $1`, bolt).Scan(&v))
		return v
	}
	cost := func(key string) float64 {
		return saleJournalNet(f.ctx, t, f.db.(*pgxpool.Pool), f.tenantID, f.companyID, key)["5000"]
	}
	// While inventory is off its port answers nobody, so finance defers to the outbox.
	deferred := func(op string, doc map[string]any) {
		t.Helper()
		ok, _ := bus.PublishSkipping(f.ctx, events.Event{Type: stockpost.EventInvoiceStockRequested, TenantID: f.tenantID, CompanyID: f.companyID,
			EntityID: conv.AsString(doc["id"]), Payload: map[string]any{"op": op, "document": doc}}, nil)
		require.True(t, ok, op)
	}
	issue := func(kind string, quantity float64, extra map[string]any) map[string]any {
		t.Helper()
		line := orderLine(bolt, quantity, 10)
		line["restock"] = kind == "credit_note"
		doc := map[string]any{"id": uuid.NewString(), "tenant_id": f.tenantID, "company_id": f.companyID, "customer_id": f.customer, "invoice_type": kind,
			"status": "sent", "invoice_number": kind + uuid.NewString()[:8], "invoice_date": time.Now().Format(time.DateOnly), "warehouse_id": f.warehouse, "items": []any{line}}
		for k, v := range extra {
			doc[k] = v
		}
		return doc
	}
	sold, returned := issue("sales", 10, nil), issue("sales", 20, nil)
	f.must("issue", f.inventory.IssueInvoiceStock(f.scope, sold))
	f.must("issue", f.inventory.IssueInvoiceStock(f.scope, returned))
	require.Equal(t, 70.0, onHand())

	off = true
	deferred(stockpost.OpRestockVoidedInvoice, sold)
	require.Equal(t, 80.0, onHand(), "goods of an invoice voided while inventory is off")
	require.Equal(t, -40.0, cost("invoice-cogs-void:"+conv.AsString(sold["id"])))

	note := issue("credit_note", 5, map[string]any{"credited_invoice_id": returned["id"]})
	deferred(stockpost.OpRestockCreditNote, note)
	require.Equal(t, 85.0, onHand(), "goods returned while inventory is off")
	deferred(stockpost.OpUnstockVoidedCreditNote, note)
	require.Equal(t, 80.0, onHand(), "the credit note is voided")

	fresh := issue("sales", 3, nil)
	deferred(stockpost.OpIssueInvoice, fresh)
	require.Equal(t, 80.0, onHand(), "a shop without inventory keeps no stock")
	deferred(stockpost.OpRestockCreditNote, issue("credit_note", 3, map[string]any{"credited_invoice_id": fresh["id"]}))
	require.Equal(t, 80.0, onHand(), "what never left stock does not come back to it")
	deferred(stockpost.OpRestockVoidedInvoice, fresh)
	require.Equal(t, 80.0, onHand())
}

func TestPOSOffStillTakesADeferredRefundOutOfTheOpenDrawer(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	register, session := seedOpenRegisterSession(ctx, t, db, tenantID, companyID)
	_, err := db.Exec(ctx, `UPDATE cashier_sessions SET opening_balance = 100 WHERE id = $1`, session)
	require.NoError(t, err)
	_, err = db.Exec(ctx, `UPDATE registers SET current_balance = 100 WHERE id = $1`, register)
	require.NoError(t, err)
	off := true
	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	bus := events.NewBus()
	subscribeModule(t, "pos", httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), DB: db, TxMgr: typedrepo.NewTxManager(db), PluginEnabled: appSwitch("pos", &off),
	}), bus)
	req := plugincaps.AdjustRegisterCashOpsRequest{RegisterID: register, SessionID: session, CompanyID: companyID, Type: "refund", Amount: 30,
		Reason: "settlement voided", ReferenceType: "payment", ReferenceID: uuid.NewString(), IdempotencyKey: "void-refund:" + uuid.NewString()}
	payload := map[string]any{}
	require.NoError(t, conv.ToStruct(req, &payload))
	for range 2 {
		ok, _ := bus.PublishSkipping(ctx, events.Event{Type: stockpost.EventRegisterCashRequested, TenantID: tenantID, CompanyID: companyID, EntityID: register, Payload: payload}, nil)
		require.True(t, ok)
	}
	var balance float64
	require.NoError(t, db.QueryRow(ctx, `SELECT current_balance::float8 FROM registers WHERE id = $1`, register).Scan(&balance))
	require.Equal(t, 70.0, balance)
}

func TestHROffStillClosesTheSignInOfALeaver(t *testing.T) {
	f := newPayrollFlow(t)
	f.withAccounts()
	off := true
	enabled := appSwitch("hr", &off)
	job := hrservice.NewEmploymentDayJob(f.db, f.people, func(ctx context.Context, tenantID, id string) bool {
		on, _ := enabled(ctx, tenantID, id)
		return on
	})
	clerk := f.login(map[string]string{f.companyID: "cashier"})
	f.employee("Clerk", map[string]any{"user_id": clerk, "termination_date": "2026-05-31", "leaving_status": "resigned"})
	require.NoError(t, job.RunAt(f.ctx, f.today("2026-06-01")))
	require.Equal(t, "inactive", f.loginStatus(clerk))
}

// Money given back while the membership app is off still ends what it paid for:
// switched on again, the member does not keep days nobody paid.
func TestMembershipsOffStillLoseTheDaysThatWerePaidBack(t *testing.T) {
	f := newMembershipFlow(t)
	sold, err := f.memberships.SellMembership(f.scope, membershipsservice.SellRequest{CustomerID: f.person, TierID: f.tierID, IdempotencyKey: "s"})
	f.must("sell", err)
	f.member(t, sold.MemberID, "active", f.endAfter(f.today, 12))

	capabilitiesOff(t, plugincaps.CapMembershipBilling)
	_, err = f.finance.Invoices().Update(f.scope, sold.InvoiceID, map[string]any{"status": "voided"})
	f.must("void", err)
	f.member(t, sold.MemberID, "pending", "")
}

// Goods a sales order set aside or sent while inventory was on are let go of and
// taken back when it is cancelled while inventory is off.
func TestInventoryOffStillFreesAndTakesBackOrderStock(t *testing.T) {
	f := newTradeFixture(t, "Order Stock Off")
	crate := f.product("crate", 3, 10, nil)
	aside := f.order(true, nil, orderLine(crate, 4, 10))
	sent := f.order(true, nil, orderLine(crate, 3, 10))
	delivery := f.run("send 3", "createSalesDelivery", m{"sales_order_id": sent, "dispatch_now": true})
	f.wantStock("while inventory is on", crate, 7, 4)

	capabilitiesOff(t, plugincaps.CapSalesOrderStock, plugincaps.CapInventoryStock, plugincaps.CapInvoiceStock)
	_, err := f.sales.SalesOrders().Update(f.scope, aside, m{"status": "cancelled"})
	f.must("cancel the order", err)
	f.wantStock("an order was cancelled", crate, 7, 0)
	f.run("take the delivery back", "cancelSalesDelivery", m{"delivery_id": delivery["delivery_id"], "reason": "refused at the door"})
	f.wantStock("a delivery came back", crate, 10, 3)
	f.books("a delivery came back", 0, 0, 0)
	f.run("invoice the order", "invoiceSalesOrder", m{"sales_order_id": sent})
	if _, held := f.stock(crate); held != 0 {
		t.Fatalf("an invoiced order still holds %v", held)
	}
}

// Commission on a payslip follows the payslip's payment while Commissions is
// off: left as paid when the payment came back, nobody would get it.
func TestCommissionsOffStillFollowThePayslip(t *testing.T) {
	f := newCommissionPayFlow(t)
	f.withPayroll(map[string]any{"commission_with_payroll": true})
	mona := f.employee("Mona", map[string]any{"salary": 1000})
	entry := f.entry(mona, 200, "2026-06-10")
	run := f.run(juneRun)
	f.approveRun(run["id"])
	pay := func() {
		f.call(flowRunner, "payPayrollRun", map[string]any{"payroll_run_id": run["id"], "payment_id": uuid.NewString(), "payment_date": "2026-06-30"})
	}
	pay()
	require.Equal(t, "paid", f.stored(entry)["status"])

	capabilitiesOff(t, plugincaps.CapCommissionPayroll)
	f.call(flowApprover, "markPayslipPaymentFailed", map[string]any{
		"payslip_id": f.slip(run["id"], mona)["id"], "return_id": uuid.NewString(), "reason": "closed account", "return_date": "2026-06-30",
	})
	require.Equal(t, "approved", f.stored(entry)["status"], "the payment came back")
	pay()
	require.Equal(t, "paid", f.stored(entry)["status"], "paid again")
}

// An order that holds a deposit keeps it while finance is off: cancelled or
// deleted, nobody would find the customer's money again.
func TestFinanceOffStillKeepsAnOrderWithItsDeposit(t *testing.T) {
	f := newDepositFixture(t, "Deposit Off")
	crate := f.product("crate", 3, 10, nil)
	order := f.order(true, nil, orderLine(crate, 2, 50))
	f.take("a deposit", order, 40, nil)
	quote, err := f.sales.Quotations().Create(f.scope, m{"customer_id": f.customer, "deposit_percent": 50, "items": []any{orderLine(crate, 2, 50)}})
	f.must("quote", err)
	for _, status := range []string{"sent", "accepted"} {
		_, err = f.sales.Quotations().Update(f.scope, conv.AsString(quote["id"]), m{"status": status})
		f.must(status, err)
	}
	f.run("half", "takeOrderDeposit", m{"quotation_id": quote["id"], "amount": 50, "payment_method": "bank_transfer", "idempotency_key": uuid.NewString()})

	capabilitiesOff(t, plugincaps.CapOrderDeposits)
	_, err = f.sales.SalesOrders().Update(f.scope, order, m{"status": "cancelled"})
	require.ErrorContains(t, err, "deposit is held")
	made := f.run("convert", "convertQuotation", m{"quotation_id": quote["id"]})

	capabilitiesOff(t)
	held := f.run("switched on again", "getOrderDeposits", m{"sales_order_id": made["sales_order_id"]})
	require.EqualValues(t, 50, held["held"], "the quotation's deposit is its order's")
}
