//go:build integration

package http_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	posmodule "github.com/LinearBits/linear-erp/internal/modules/pos"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// depositFixture is a trading company that takes deposits, with a till open.
type depositFixture struct {
	*tradeFixture
	register, session, cashier, bank string
}

func newDepositFixture(t *testing.T, name string) *depositFixture {
	t.Helper()
	return withDeposits(newTradeFixture(t, name))
}

// withDeposits lets a trading company take deposits.
func withDeposits(trade *tradeFixture) *depositFixture {
	trade.t.Helper()
	f := &depositFixture{tradeFixture: trade}
	f.deps.Registry.Register(plugincaps.CapOrderDeposits, f.finance)
	f.deps.Registry.Register(plugincaps.CapDepositHolding, financemodule.NewDepositHoldingPort(f.finance))
	f.deps.Registry.Register(plugincaps.CapFinanceReceivables, financemodule.NewFinanceReceivablesPort(f.finance))
	pool := f.db.(*pgxpool.Pool)
	pos := posservice.NewService(httpTestDepsWith(f.port, pluginkit.ServiceDeps{
		Config: testutil.Config(), DB: pool, TxMgr: typedrepo.NewTxManager(pool),
	}), posrepo.NewRepository(pool))
	f.deps.Registry.Register(plugincaps.CapPOSLookup, posmodule.NewPOSLookupPort(pos))
	f.deps.Registry.Register(plugincaps.CapPOSSessionOps, posmodule.NewSessionOpsPort(pos))
	f.register, f.session, f.cashier = uuid.NewString(), uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Till', 'open')`, f.register, f.tenantID, f.companyID, f.warehouse)
	f.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, hire_date) VALUES ($1, $2, $3, 'Cashier', 'active', '2025-01-01')`, f.cashier, f.tenantID, f.companyID)
	f.exec(`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance) VALUES ($1, $2, $3, $4, $5, 'open', 100)`,
		f.session, f.tenantID, f.companyID, f.register, f.cashier)
	f.bank = f.text(`SELECT id::text FROM chart_of_accounts WHERE tenant_id = $1 AND account_code = '1010'`, f.tenantID)
	return f
}

func (f *tradeFixture) exec(q string, args ...any) {
	f.t.Helper()
	_, err := f.db.Exec(f.ctx, q, args...)
	f.must(q, err)
}

func (f *tradeFixture) number(q string, args ...any) float64 {
	f.t.Helper()
	var v float64
	f.must(q, f.db.QueryRow(f.ctx, q, args...).Scan(&v))
	return v
}

func (f *tradeFixture) text(q string, args ...any) string {
	f.t.Helper()
	var v string
	f.must(q, f.db.QueryRow(f.ctx, q, args...).Scan(&v))
	return v
}

func (f *depositFixture) void(step string, payment any) {
	f.t.Helper()
	res, err := f.finance.VoidPaymentAccounting(f.scope, financetypes.VoidPaymentAccountingRequest{PaymentID: conv.AsString(payment), Reason: step})
	f.must(step, err)
	require.True(f.t, res.Success, step)
}

func (f *depositFixture) take(step, order string, amount float64, extra m) map[string]any {
	f.t.Helper()
	return f.run(step, "takeOrderDeposit", depositCall(order, amount, extra))
}

func depositCall(order string, amount float64, extra m) m {
	req := m{"sales_order_id": order, "amount": amount, "payment_method": "bank_transfer", "idempotency_key": uuid.NewString()}
	for k, v := range extra {
		req[k] = v
	}
	return req
}

func (f *depositFixture) till(extra m) m {
	req := m{"payment_method": "cash", "register_id": f.register, "session_id": f.session}
	for k, v := range extra {
		req[k] = v
	}
	return req
}

// wantMoney checks what an order holds, what its invoices have settled, and
// the status its list shows; and that the books owe the customer what is held.
func (f *depositFixture) wantMoney(step, order string, held, paid float64, status string) {
	f.t.Helper()
	out := f.run(step, "getOrderDeposits", m{"sales_order_id": order})
	row := f.row("SalesOrder", order)
	require.Equal(f.t, []any{held, paid, status}, []any{out["held"], out["paid"], row["payment_status"]}, step)
	require.InDelta(f.t, -held, f.byAccount(step)["2360"], 1e-9, "%s: owed back on the books", step)
	require.Zero(f.t, f.number(`SELECT COUNT(*) FROM (SELECT 1 FROM transaction_ledgers WHERE tenant_id = $1
		GROUP BY journal_id HAVING ABS(SUM(debit) - SUM(credit)) > 0.00001) x`, f.tenantID), "%s: journals balance", step)
}

func (f *tradeFixture) invoiceState(id any) (status string, paid, due float64) {
	f.t.Helper()
	row := f.row("Invoice", conv.AsString(id))
	return conv.AsString(row["status"]), conv.ToFloat64(row["amount_paid"]), conv.ToFloat64(row["balance_due"])
}

// A deposit is asked for as a share of the order, taken at the office, and
// settles the order's invoices in the order they are issued, and no other
// invoice of the customer. A voided invoice gives its part back.
func TestOrderDepositSettlesItsOwnInvoices(t *testing.T) {
	f := newDepositFixture(t, "Deposit")
	crate := f.product("crate", 3, 40, nil)
	older := f.run("an older order's invoice", "invoiceSalesOrder", m{"sales_order_id": f.order(true, nil, orderLine(crate, 2, 10))})
	order := f.order(true, m{"deposit_percent": 30}, orderLine(crate, 10, 10))

	asked := f.run("asked", "getOrderDeposits", m{"sales_order_id": order})
	require.Equal(t, []any{30.0, 30.0, 100.0, true}, []any{asked["asked"], asked["asked_left"], asked["left_to_pay"], asked["can_take"]})
	f.refused("more than the order", "takeOrderDeposit", depositCall(order, 100.01, nil), "more than")

	key := uuid.NewString()
	first := f.take("30%", order, 30, m{"idempotency_key": key, "reference": "TRX-1"})
	again := f.take("the same request", order, 30, m{"idempotency_key": key, "reference": "TRX-1"})
	require.Equal(t, first["deposit"].(m)["id"], again["deposit"].(m)["id"])
	require.Equal(t, true, again["deposit"].(m)["replayed"])
	f.wantMoney("held", order, 30, 0, "partially_paid")
	status, _, due := f.invoiceState(older["invoice_id"])
	require.Equal(t, []any{"sent", 20.0}, []any{status, due}, "the customer's older invoice is left alone")

	four := f.run("bill 4", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 4}}})
	status, paid, due := f.invoiceState(four["invoice_id"])
	require.Equal(t, []any{"partially_paid", 30.0, 10.0}, []any{status, paid, due})
	f.wantMoney("first invoice", order, 0, 30, "partially_paid")

	// More money settles what is already owed on the order and holds the rest.
	f.take("50 more", order, 50, nil)
	status, _, due = f.invoiceState(four["invoice_id"])
	require.Equal(t, []any{"paid", 0.0}, []any{status, due})
	f.wantMoney("50 more", order, 40, 40, "partially_paid")
	rest := f.run("bill the rest", "invoiceSalesOrder", m{"sales_order_id": order})
	status, _, due = f.invoiceState(rest["invoice_id"])
	require.Equal(t, []any{"partially_paid", 20.0}, []any{status, due})
	f.wantMoney("all billed", order, 0, 80, "partially_paid")

	f.voidInvoice(rest["invoice_id"])
	f.wantMoney("the rest voided", order, 40, 40, "partially_paid")
	rest = f.run("bill the rest again", "invoiceSalesOrder", m{"sales_order_id": order})
	f.wantMoney("billed again", order, 0, 80, "partially_paid")
	require.Equal(t, "This sales order is fully invoiced. Receive the payment on its invoice.",
		f.run("billed again", "getOrderDeposits", m{"sales_order_id": order})["take_refusal"])
	f.refused("a deposit on a billed order", "takeOrderDeposit", depositCall(order, 5, nil), "fully invoiced")

	_, err := f.finance.Payments().Create(f.scope, m{
		"payment_type": "receipt", "customer_id": f.customer, "reference_type": "invoice", "reference_id": rest["invoice_id"], "status": "completed",
		"amount": 20.0, "payment_method": "bank_transfer", "direction": "in",
	})
	f.must("pay the rest", err)
	f.wantMoney("paid", order, 0, 100, "paid")
	require.InDelta(t, 20, f.byAccount("paid")["1100"], 1e-9, "only the older invoice is owed")

	statement, err := f.finance.CustomerStatement(f.scope, f.customer, "", "")
	f.must("statement", err)
	used := map[string]float64{}
	for _, line := range statement.Lines {
		used[line.Kind] += line.Debit - line.Credit
	}
	require.Equal(t, []any{-120.0, 40.0, 20.0}, []any{used["deposit"], used["deposit_void"], statement.ClosingBalance})
}

// Money held keeps an order from being cancelled until somebody decides what
// becomes of it: part goes back at the till, part stays with the company for a
// reason, and each decision can be undone.
func TestOrderDepositRefundedAndKept(t *testing.T) {
	f := newDepositFixture(t, "Release")
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, m{"deposit_amount": 40}, orderLine(crate, 10, 10))
	drawer := func() float64 {
		return f.number(`SELECT COALESCE(SUM(CASE WHEN movement_type IN ('pay_in', 'cash_in') THEN amount ELSE -amount END), 0)::float8 FROM cash_movements WHERE session_id = $1 AND deleted_at IS NULL`, f.session)
	}
	cash := func(step string) float64 { return f.byAccount(step)["1000"] }

	taken := f.take("at the till", order, 60, f.till(nil))
	f.take("the same request twice does not touch the drawer twice", order, 60, f.till(m{"idempotency_key": f.text(`SELECT raw_payload->>'idempotency_key' FROM payments WHERE id = $1`, taken["deposit"].(m)["id"])}))
	require.Equal(t, 60.0, drawer(), "the drawer holds the deposit")
	require.InDelta(t, 60, cash("taken"), 1e-9)
	f.wantMoney("taken", order, 60, 0, "partially_paid")

	_, err := f.sales.SalesOrders().Update(f.scope, order, m{"status": "cancelled"})
	require.ErrorContains(t, err, "Refund it or keep it first")
	draft := f.order(false, nil, orderLine(crate, 1, 10))
	onDraft := f.take("on a draft", draft, 5, nil)
	other := f.create("Customer", m{"full_name": "Someone else"})
	_, err = f.sales.SalesOrders().Update(f.scope, draft, m{"customer_id": other})
	require.ErrorContains(t, err, "before you change the customer")
	require.ErrorContains(t, f.sales.SalesOrders().Delete(f.scope, draft), "before you delete it")
	f.void("void it", onDraft["deposit"].(m)["id"])
	_, err = f.sales.SalesOrders().Update(f.scope, draft, m{"customer_id": other})
	f.must("now it can", err)

	refund := m{"sales_order_id": order, "amount": 25, "reason": "changed their mind", "register_id": f.register, "session_id": f.session, "payment_method": "cash", "idempotency_key": uuid.NewString()}
	back := f.run("refund 25", "refundOrderDeposit", refund)
	require.Equal(t, back["release"].(m)["refund_id"], f.run("the same refund", "refundOrderDeposit", refund)["release"].(m)["refund_id"])
	require.Equal(t, 35.0, drawer())
	f.wantMoney("refunded", order, 35, 0, "partially_paid")

	income := f.text(`SELECT id::text FROM chart_of_accounts WHERE tenant_id = $1 AND account_code = '4000'`, f.tenantID)
	keep := m{"sales_order_id": order, "account_id": income, "reason": "goods were made to size", "idempotency_key": uuid.NewString()}
	f.refused("keep without a reason", "keepOrderDeposit", m{"sales_order_id": order, "account_id": income, "idempotency_key": uuid.NewString()}, "Say why")
	receivable := f.text(`SELECT id::text FROM chart_of_accounts WHERE tenant_id = $1 AND account_code = '1100'`, f.tenantID)
	f.refused("keep on an account that is no income", "keepOrderDeposit", m{"sales_order_id": order, "account_id": receivable, "reason": "x", "idempotency_key": uuid.NewString()}, "income account")
	kept := f.run("keep the rest", "keepOrderDeposit", keep)
	f.run("the same keep", "keepOrderDeposit", keep)
	require.Equal(t, 35.0, kept["release"].(m)["amount"])
	f.wantMoney("kept", order, 0, 0, "unpaid")
	require.InDelta(t, -35, f.byAccount("kept")["4000"], 1e-9)

	var use string
	for _, u := range kept["order"].(m)["deposits"].([]any)[0].(m)["uses"].([]any) {
		if u.(m)["kind"] == "kept" {
			use = conv.AsString(u.(m)["id"])
		}
	}
	f.run("undo it", "returnKeptDeposit", m{"sales_order_id": order, "use_id": use, "reason": "wrong order"})
	f.refused("undo it twice", "returnKeptDeposit", m{"sales_order_id": order, "use_id": use}, "")
	f.wantMoney("held again", order, 35, 0, "partially_paid")

	// Voiding the refund puts its money back in the drawer and on the order.
	f.void("void the refund", back["release"].(m)["refund_id"])
	f.wantMoney("refund voided", order, 60, 0, "partially_paid")
	require.Equal(t, 60.0, drawer())
	f.void("void the deposit", taken["deposit"].(m)["id"])
	f.wantMoney("deposit voided", order, 0, 0, "unpaid")
	require.Equal(t, 0.0, drawer())
	require.Empty(t, f.byAccount("all undone"))

	_, err = f.sales.SalesOrders().Update(f.scope, order, m{"status": "cancelled"})
	f.must("cancel", err)
	f.refused("a deposit on a cancelled order", "takeOrderDeposit", depositCall(order, 5, nil), "cancelled")
}

// A deposit that settled an invoice is not voided or refunded under it.
func TestUsedOrderDepositStaysUsed(t *testing.T) {
	f := newDepositFixture(t, "Used")
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, nil, orderLine(crate, 10, 10))
	taken := f.take("40", order, 40, nil)
	invoice := f.run("bill 3", "invoiceSalesOrder", m{"sales_order_id": order, "lines": []any{m{"line": 0, "quantity": 3}}})
	f.refused("refund more than is held", "refundOrderDeposit", m{"sales_order_id": order, "amount": 11, "payment_account_id": f.bank, "idempotency_key": uuid.NewString()}, "")
	f.void("voiding the deposit takes it off the invoice", taken["deposit"].(m)["id"])
	status, paid, due := f.invoiceState(invoice["invoice_id"])
	require.Equal(t, []any{"sent", 0.0, 30.0}, []any{status, paid, due})
	f.wantMoney("voided", order, 0, 0, "unpaid")
}

// An accepted quotation takes a deposit, and its sales order carries it on.
func TestQuotationDepositMovesToItsOrder(t *testing.T) {
	f := newDepositFixture(t, "Quote")
	crate := f.product("crate", 3, 40, nil)
	quote, err := f.sales.Quotations().Create(f.scope, m{"customer_id": f.customer, "deposit_percent": 50, "items": []any{orderLine(crate, 10, 10)}})
	f.must("quote", err)
	id := conv.AsString(quote["id"])
	call := m{"quotation_id": id, "amount": 50, "payment_method": "bank_transfer", "idempotency_key": uuid.NewString()}
	f.refused("before it is accepted", "takeOrderDeposit", call, "accepts the quotation")
	for _, status := range []string{"sent", "accepted"} {
		_, err = f.sales.Quotations().Update(f.scope, id, m{"status": status})
		f.must(status, err)
	}
	f.run("half", "takeOrderDeposit", call)
	if err := f.sales.Quotations().Delete(f.scope, id); err == nil {
		t.Fatal("a quotation that holds money was deleted")
	}
	made := f.run("convert", "convertQuotation", m{"quotation_id": id})
	order := conv.AsString(made["sales_order_id"])
	require.Equal(t, 50.0, conv.ToFloat64(f.row("SalesOrder", order)["deposit_percent"]))
	f.wantMoney("on the order", order, 50, 0, "partially_paid")
	f.run("the request again, after the conversion", "takeOrderDeposit", call)
	f.wantMoney("still once", order, 50, 0, "partially_paid")
	_, err = f.sales.SalesOrders().Update(f.scope, order, m{"status": "confirmed"})
	f.must("confirm", err)
	invoice := f.run("bill it", "invoiceSalesOrder", m{"sales_order_id": order})
	status, _, due := f.invoiceState(invoice["invoice_id"])
	require.Equal(t, []any{"partially_paid", 50.0}, []any{status, due})
}

// Two tills take the whole order at once: one deposit is taken. The same
// request twice at once is one deposit too.
func TestTwoDepositsAtOnce(t *testing.T) {
	f := newDepositFixture(t, "Race")
	crate := f.product("crate", 3, 40, nil)
	both := func(a, b m) (ok int) {
		t.Helper()
		codes := make([]int, 2)
		var wg sync.WaitGroup
		for i, req := range []m{a, b} {
			wg.Add(1)
			go func() { defer wg.Done(); codes[i], _ = f.post("takeOrderDeposit", req) }()
		}
		wg.Wait()
		for _, code := range codes {
			if code == http.StatusOK {
				ok++
			}
		}
		return ok
	}
	order := f.order(true, nil, orderLine(crate, 1, 100))
	require.Equal(t, 1, both(depositCall(order, 100, nil), depositCall(order, 100, f.till(nil))))
	f.wantMoney("once", order, 100, 0, "paid")
	second := f.order(true, nil, orderLine(crate, 1, 100))
	same := depositCall(second, 100, nil)
	require.Equal(t, 2, both(same, same))
	require.Equal(t, 100.0, f.run("the second", "getOrderDeposits", m{"sales_order_id": second})["held"])

	// An invoice issued while a refund runs: the money is used once.
	third := f.order(true, nil, orderLine(crate, 1, 100))
	f.take("third", third, 100, nil)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); f.post("invoiceSalesOrder", m{"sales_order_id": third}) }()
	go func() {
		defer wg.Done()
		f.post("refundOrderDeposit", m{"sales_order_id": third, "payment_account_id": f.bank, "idempotency_key": uuid.NewString()})
	}()
	wg.Wait()
	out := f.run("third", "getOrderDeposits", m{"sales_order_id": third})
	uses := out["deposits"].([]any)[0].(m)["uses"].([]any)
	require.Len(t, uses, 1)
	require.Equal(t, 0.0, out["held"])
}

func TestOrderDepositStaysInItsCompany(t *testing.T) {
	f := newDepositFixture(t, "Mine")
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, nil, orderLine(crate, 1, 100))
	f.take("mine", order, 60, nil)
	f.run("part back", "refundOrderDeposit", m{"sales_order_id": order, "amount": 10, "payment_account_id": f.bank, "idempotency_key": uuid.NewString()})
	other := newDepositFixture(t, "Theirs")
	other.refused("read", "getOrderDeposits", m{"sales_order_id": order}, "not found")
	other.refused("take", "takeOrderDeposit", depositCall(order, 5, nil), "not found")
	other.refused("refund", "refundOrderDeposit", m{"sales_order_id": order, "payment_method": "bank_transfer", "idempotency_key": uuid.NewString()}, "not found")
	require.Equal(t, 1.0, f.number(`SELECT COUNT(*)::float8 FROM deposit_uses WHERE tenant_id = $1`, f.tenantID))
	rls := testutil.OpenIntegrationRLSDBPool(t, f.ctx)
	for scope, want := range map[context.Context]float64{f.scope: 1, other.scope: 0} {
		var seen float64
		require.NoError(t, rls.QueryRow(scope, `SELECT COUNT(*)::float8 FROM deposit_uses`).Scan(&seen))
		require.Equal(t, want, seen)
	}
}

// With a chain on customer refunds a refund from an account waits, holds the
// money meanwhile, and pays or not as its approver decides. At a till there is
// nobody to wait for.
func TestDepositRefundWaitsForApproval(t *testing.T) {
	f := newDepositFixture(t, "Chain")
	crate := f.product("crate", 3, 40, nil)
	order := f.order(true, nil, orderLine(crate, 1, 100))
	f.take("60", order, 60, nil)
	f.exec(`INSERT INTO approval_chains (id, tenant_id, company_id, name, record_type, is_active, stages, created_at, updated_at, version)
		VALUES ($1, $2, $3, 'Refunds', 'customer_refund', true, '[{"name":"Finance","approver":{"type":"role","role":"manager"},"required_approvals":1}]', now(), now(), 1)`,
		uuid.NewString(), f.tenantID, f.companyID)
	refund := func(amount float64) m {
		return m{"sales_order_id": order, "amount": amount, "payment_account_id": f.bank, "idempotency_key": uuid.NewString()}
	}
	f.refused("at the till", "refundOrderDeposit", m{"sales_order_id": order, "amount": 5, "register_id": f.register, "session_id": f.session, "payment_method": "cash", "idempotency_key": uuid.NewString()}, "")
	decide := func(refundID any, decision string) {
		t.Helper()
		requestID := f.text(`SELECT id::text FROM approval_workflows WHERE tenant_id = $1 AND entity_id = $2 AND status = 'pending'`, f.tenantID, refundID)
		approver := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "approver", Role: "manager"})
		f.must(decision, typedrepo.NewTxManager(f.db.(*pgxpool.Pool)).WithTx(approver, func(txCtx context.Context, _ db.Tx) error {
			row, err := f.port.Get(txCtx, approvalchain.RequestEntity, requestID)
			if err != nil {
				return err
			}
			row[approvalchain.HistoryField] = []map[string]any{{approvalchain.HistoryDecisionKey: decision, approvalchain.HistoryReasonKey: "looked at"}}
			return approvalchain.ApplyOutcome(txCtx, row, decision)
		}))
	}
	waiting := f.run("20 back", "refundOrderDeposit", refund(20))
	require.Equal(t, 20.0, waiting["order"].(m)["awaiting_refund"])
	f.wantMoney("waiting", order, 60, 0, "partially_paid")
	f.refused("the waiting money again", "refundOrderDeposit", refund(50), "")
	decide(waiting["release"].(m)["refund_id"], approvalchain.StatusRejected)
	f.wantMoney("rejected", order, 60, 0, "partially_paid")
	require.Equal(t, 0.0, f.run("rejected", "getOrderDeposits", m{"sales_order_id": order})["awaiting_refund"])

	waiting = f.run("60 back", "refundOrderDeposit", refund(60))
	decide(waiting["release"].(m)["refund_id"], approvalchain.StatusApproved)
	f.wantMoney("approved", order, 0, 0, "unpaid")
	require.Empty(t, f.byAccount("approved"))
}
