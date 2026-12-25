//go:build integration

package http_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// layawayFixture is a shop that sets goods aside at its till, with lamps at 25.
type layawayFixture struct {
	*depositFixture
	cashierTill *depositFixture
	lamp        string
}

func newLayawayFixture(t *testing.T, name string) *layawayFixture {
	t.Helper()
	return withLayaways(newDepositFixture(t, name))
}

func withLayaways(shop *depositFixture) *layawayFixture {
	shop.t.Helper()
	approval.SetSigningSecret("layaway-approvals")
	shop.t.Cleanup(func() { approval.SetSigningSecret("") })
	f := &layawayFixture{depositFixture: shop}
	f.setting("layaway", "true")
	f.lamp = f.product("lamp", 10, 8, map[string]any{"price": 25})
	f.cashierTill = f.asCashier()
	return f
}

func (f *layawayFixture) ask(extra m) m {
	req := m{
		"register_id": f.register, "session_id": f.session, "customer_id": f.customer,
		"lines": []any{m{"product_id": f.lamp, "quantity": 4}}, "total": 100, "amount": 20,
		"payment_method": "cash", "idempotency_key": uuid.NewString(),
	}
	for k, v := range extra {
		req[k] = v
	}
	return req
}

// setAside is a layaway of four lamps with a first payment of 20.
func (f *layawayFixture) setAside(step string, extra m) string {
	f.t.Helper()
	made := f.cashierTill.run(step, "createLayaway", f.ask(extra))
	return made["order"].(m)["sales_order_id"].(string)
}

func (f *layawayFixture) atTill(order string, extra m) m {
	req := m{"register_id": f.register, "session_id": f.session, "sales_order_id": order}
	for k, v := range extra {
		req[k] = v
	}
	return req
}

func (f *layawayFixture) cancel(order, method, token string) m {
	return f.atTill(order, m{"payment_method": method, "reason": "Changed her mind", "approval_token": token, "idempotency_key": uuid.NewString()})
}

func (f *layawayFixture) approve(order string, amount float64) string {
	f.t.Helper()
	token, err := approval.Issue("boss", f.tenantID, f.companyID, approval.Binding{Action: approval.ActionRefundDeposit, ResourceID: order, Amount: &amount}, time.Now())
	f.must("approve", err)
	return token
}

func (f *layawayFixture) drawer() float64 {
	f.t.Helper()
	return f.number(`SELECT COALESCE(SUM(CASE WHEN movement_type = 'pay_in' THEN amount ELSE -amount END), 0)::float8 FROM cash_movements WHERE session_id = $1`, f.session)
}

// A cashier sets goods aside with a first payment, takes further ones and hands
// the goods over once they are paid for. Until then the goods are held, not
// sold: the books show money owed to the customer, no revenue and no cost.
func TestLayawayFromFirstPaymentToCollection(t *testing.T) {
	f := newLayawayFixture(t, "Layaway")
	till := f.cashierTill
	quote := till.run("quote", "quoteLayaway", m{"register_id": f.register, "session_id": f.session, "customer_id": f.customer, "lines": []any{m{"product_id": f.lamp, "quantity": 4}}})
	last := time.Now().UTC().AddDate(0, 0, 30)
	require.Equal(t, []any{100.0, 20.0, 0.0}, []any{quote["total"], quote["first_payment"], quote["keep_percent"]})
	require.WithinDuration(t, last, mustDay(t, quote["collect_by"]), 48*time.Hour)

	till.refused("less than the first payment", "createLayaway", f.ask(m{"amount": 19.99}), "at least")
	till.refused("a price that changed", "createLayaway", f.ask(m{"total": 90}), "A price changed")
	till.refused("later than the rule", "createLayaway", f.ask(m{"collect_by": last.AddDate(0, 0, 5).Format(time.DateOnly)}), "at most")
	till.refused("yesterday", "createLayaway", f.ask(m{"collect_by": last.AddDate(0, 0, -35).Format(time.DateOnly)}), "today or later")
	till.refused("nobody", "createLayaway", f.ask(m{"customer_id": ""}), "Choose the customer")
	till.refused("more than the shop has", "createLayaway", f.ask(m{"lines": []any{m{"product_id": f.lamp, "quantity": 9}}, "total": 225, "amount": 45}), "not enough of these here")
	f.wantStock("nothing held by a refusal", f.lamp, 8, 0)
	require.Zero(t, f.number(`SELECT COUNT(*)::float8 FROM sales_orders WHERE tenant_id = $1`, f.tenantID))

	req := f.ask(m{"notes": "Collect after payday"})
	made := till.run("set aside", "createLayaway", req)
	order := made["order"].(m)["sales_order_id"].(string)
	again := till.run("the same request", "createLayaway", req)
	require.Equal(t, order, again["order"].(m)["sales_order_id"])
	require.Equal(t, made["deposit"].(m)["id"], again["deposit"].(m)["id"])
	require.Equal(t, []any{"confirmed", 20.0, 80.0, "open"}, []any{made["order"].(m)["status"], made["order"].(m)["held"], made["order"].(m)["left_to_pay"], made["order"].(m)["layaway"].(m)["state"]})
	f.wantStock("held", f.lamp, 8, 4)
	f.wantMoney("first payment", order, 20, 0, "partially_paid")
	require.Zero(t, f.byAccount("no sale")["4000"])

	till.refused("collect before it is paid", "collectLayaway", f.atTill(order, nil), "80.00 is left to pay")
	f.refused("invoice it at the office", "invoiceSalesOrder", m{"sales_order_id": order}, "set aside until they are paid for")
	f.refused("send it from the office", "createSalesDelivery", m{"sales_order_id": order, "dispatch_now": true, "lines": []any{m{"line": 0, "quantity": 4}}}, "set aside until they are paid for")
	till.take("the rest", order, 80, till.till(nil))
	out := till.run("collect", "collectLayaway", f.atTill(order, nil))
	repeat := till.run("collect again", "collectLayaway", f.atTill(order, nil))
	require.Equal(t, out["invoice_id"], repeat["invoice_id"])
	require.Equal(t, "collected", out["order"].(m)["layaway"].(m)["state"])
	status, paid, due := f.invoiceState(out["invoice_id"])
	require.Equal(t, []any{"paid", 100.0, 0.0}, []any{status, paid, due})
	f.wantStock("gone", f.lamp, 4, 0)
	f.wantMoney("collected", order, 0, 100, "paid")
	require.Equal(t, 100.0, f.drawer())
	till.refused("cancel what was collected", "cancelLayaway", f.cancel(order, "cash", ""), "Take them back as a return")
}

func mustDay(t *testing.T, v any) time.Time {
	t.Helper()
	day, err := time.Parse(time.DateOnly, v.(string))
	require.NoError(t, err)
	return day
}

// Invoices wait for review in this company, but goods handed over are invoiced
// at once. Goods for adults need the buyer's age when they are handed over.
func TestLayawayCollectionChecksTheBuyer(t *testing.T) {
	f := newLayawayFixture(t, "Adults")
	f.setting("order_invoice_status", `"draft"`)
	f.exec(`UPDATE products SET requires_age_verification = true, min_age = 18 WHERE id = $1`, f.lamp)
	order := f.setAside("set aside", m{"amount": 100})
	f.cashierTill.refused("nobody checked", "collectLayaway", f.atTill(order, nil), "check the buyer")
	out := f.cashierTill.run("checked", "collectLayaway", f.atTill(order, m{"verified_age": 18}))
	status, _, _ := f.invoiceState(out["invoice_id"])
	require.Equal(t, "paid", status)
	f.wantStock("gone", f.lamp, 4, 0)
}

// Goods told apart by serial number are chosen when they are handed over, and
// come back like any other sale when their invoice is voided: what was paid is
// owed to the customer again.
func TestLayawayOfSerialGoods(t *testing.T) {
	f := newLayawayFixture(t, "Serials")
	phone := f.product("phone", 5, 2, m{"track_serial_numbers": true, "price": 40})
	for _, sn := range []string{"SN-1", "SN-2"} {
		f.create("SerialNumber", m{"product_id": phone, "warehouse_id": f.warehouse, "serial": sn, "status": "available"})
	}
	order := f.setAside("set aside", m{"lines": []any{m{"product_id": phone, "quantity": 1}}, "total": 40, "amount": 40})
	opened := f.cashierTill.run("open", "getTillOrder", m{"register_id": f.register, "sales_order_id": order})
	require.Equal(t, []any{"serial", f.warehouse}, []any{opened["lines"].([]any)[0].(m)["tracks"], opened["warehouse_id"]})
	f.cashierTill.refused("which one", "collectLayaway", f.atTill(order, nil), "serial")
	f.wantMoney("still held", order, 40, 0, "paid")
	out := f.cashierTill.run("this one", "collectLayaway", f.atTill(order, m{"units": []any{m{"line": 0, "serial_numbers": []string{"SN-2"}}}}))
	require.Equal(t, "sold", f.text(`SELECT status FROM serial_numbers WHERE tenant_id = $1 AND serial = 'SN-2'`, f.tenantID))
	f.wantStock("one left", phone, 1, 0)

	f.voidInvoice(out["invoice_id"])
	f.wantStock("back, and held for the order", phone, 2, 1)
	f.wantMoney("owed again", order, 40, 0, "paid")
	again := f.cashierTill.run("collect after all", "collectLayaway", f.atTill(order, m{"units": []any{m{"line": 0, "serial_numbers": []string{"SN-1"}}}}))
	require.NotEqual(t, out["invoice_id"], again["invoice_id"])
	f.wantMoney("settled", order, 0, 40, "paid")
}

// A set is handed over as it was put aside, whatever goes into it since, also
// after the invoice was voided. What it had is what comes back.
func TestLayawayOfASetThatChanged(t *testing.T) {
	f := newLayawayFixture(t, "Set")
	cup, tray, spoon := f.product("cup", 2, 20, nil), f.product("tray", 5, 10, nil), f.product("spoon", 1, 0, nil)
	set := f.create("Product", m{"name": "tea set", "sku": "SET", "product_type": "bundle", "price": 40})
	f.madeOf(set, map[string]float64{cup: 4, tray: 1})
	order := f.setAside("set aside", m{"lines": []any{m{"product_id": set, "quantity": 2}}, "total": 80, "amount": 80})
	f.wantStock("held", cup, 20, 8)
	f.madeOf(set, map[string]float64{cup: 1, spoon: 1})
	opened := f.cashierTill.run("open", "getTillOrder", m{"register_id": f.register, "sales_order_id": order})
	require.Equal(t, "open", opened["order"].(m)["layaway"].(m)["state"])
	collected := func(step string) any {
		out := f.cashierTill.run(step, "collectLayaway", f.atTill(order, nil))
		f.wantStock(step, cup, 12, 0)
		f.wantStock(step, tray, 8, 0)
		f.wantStock(step, spoon, 0, 0)
		return out["invoice_id"]
	}
	f.voidInvoice(collected("collected"))
	f.wantStock("back, and held for the customer", cup, 20, 8)
	f.wantStock("back, and held for the customer", tray, 10, 2)
	collected("collected after all")
}

// A layaway whose bundle (or a component of it) was archived after being set
// aside must still be collectable so the held stock leaves cleanly.
func TestLayawayOfArchivedBundleStillCollects(t *testing.T) {
	f := newLayawayFixture(t, "ArchivedSet")
	cup, tray := f.product("cup", 2, 20, nil), f.product("tray", 5, 10, nil)
	set := f.create("Product", m{"name": "archived tea set", "sku": "ASET", "product_type": "bundle", "price": 40})
	f.madeOf(set, map[string]float64{cup: 2, tray: 1})
	order := f.setAside("set aside", m{"lines": []any{m{"product_id": set, "quantity": 2}}, "total": 80, "amount": 80})
	f.wantStock("held", cup, 20, 4)
	f.exec(`UPDATE products SET archived = true WHERE id IN ($1, $2)`, set, tray)
	f.cashierTill.run("collected", "collectLayaway", f.atTill(order, nil))
	f.wantStock("released", cup, 16, 0)
	f.wantStock("released", tray, 8, 0)
}

// Goods set aside stay where they are while others are moved to another shop or
// counted, and whoever needs them is told why. Any till of the shop hands them
// over from the warehouse they wait in.
func TestSetAsideGoodsStayInTheirWarehouse(t *testing.T) {
	f := newLayawayFixture(t, "Elsewhere")
	f.exec(`UPDATE products SET allow_negative_stock = false WHERE id = $1`, f.lamp)
	order := f.setAside("set aside", nil)
	other := f.create("Warehouse", m{"name": "Second shop", "code": "SHOP2"})
	move := func(quantity float64) error {
		_, err := f.inventory.CreateStockTransfer(f.scope, inventorytypes.CreateStockTransferRequest{
			FromWarehouseID: f.warehouse, ToWarehouseID: other, ReceiveNow: true,
			Items: []inventorytypes.CreateStockTransferLine{{ProductID: f.lamp, Quantity: quantity}},
		})
		return err
	}
	require.ErrorContains(t, move(5), "lamp: 4 available, 5 requested")
	f.must("move what is free", move(4))
	f.wantAt("moved", f.lamp, other, 4)
	counter := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-counter", Role: "tenant_admin"})
	count, err := f.inventory.CreateStockCount(counter, inventorytypes.CreateStockCountRequest{
		WarehouseID: f.warehouse, Items: []map[string]any{{"product_id": f.lamp, "counted_quantity": 3}},
	})
	f.must("one is missing", err)
	_, err = f.inventory.ApproveStockCount(counter, inventorytypes.ApproveStockCountRequest{StockCountID: count.StockCountID})
	require.ErrorContains(t, err, "this would leave 3 on hand, and 4 are set aside for customers")

	register, session, cashier := uuid.NewString(), uuid.NewString(), uuid.NewString()
	f.exec(`INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, status) VALUES ($1, $2, $3, $4, 'Second till', 'open')`, register, f.tenantID, f.companyID, other)
	f.exec(`INSERT INTO employees (id, tenant_id, company_id, full_name, employment_status, hire_date) VALUES ($1, $2, $3, 'Second cashier', 'active', '2025-01-01')`, cashier, f.tenantID, f.companyID)
	f.exec(`INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, cashier_id, status, opening_balance) VALUES ($1, $2, $3, $4, $5, 'open', 100)`,
		session, f.tenantID, f.companyID, register, cashier)
	f.take("the rest", order, 80, m{"payment_method": "cash", "register_id": register, "session_id": session})
	f.run("collect at the other till", "collectLayaway", m{"register_id": register, "session_id": session, "sales_order_id": order})
	f.wantAt("collected", f.lamp, f.warehouse, 0)
	f.wantAt("collected", f.lamp, other, 4)
}

// A cancelled layaway puts the goods back on sale and pays everything back
// unless the company keeps a part, which is the part agreed on the day the
// goods were set aside.
func TestLayawayCancelled(t *testing.T) {
	f := newLayawayFixture(t, "Cancel")
	till := f.cashierTill
	order := f.setAside("set aside", nil)
	till.refused("without a reason", "cancelLayaway", f.atTill(order, m{"idempotency_key": uuid.NewString()}), "Say why")
	till.refused("alone", "cancelLayaway", f.cancel(order, "cash", ""), "must approve this refund")
	f.wantStock("still held", f.lamp, 8, 4)
	f.wantMoney("still held", order, 20, 0, "partially_paid")
	req := f.cancel(order, "cash", f.approve(order, 20))
	for _, step := range []string{"cancelled", "the same request"} {
		out := till.run(step, "cancelLayaway", req)
		require.Equal(t, []any{20.0, 0.0, "cancelled", "Changed her mind"},
			[]any{out["refunded"], out["kept"], out["order"].(m)["layaway"].(m)["state"], out["order"].(m)["layaway"].(m)["cancel_reason"]}, step)
	}
	f.wantStock("back on sale", f.lamp, 8, 0)
	f.wantMoney("paid back", order, 0, 0, "unpaid")
	require.Zero(t, f.drawer())
	till.refused("collect it now", "collectLayaway", f.atTill(order, nil), "went back on sale")
	till.refused("pay for it now", "takeOrderDeposit", depositCall(order, 5, f.till(nil)), "cancelled")

	agreed := f.setAside("agreed before the rule", nil)
	income := f.text(`SELECT id::text FROM chart_of_accounts WHERE tenant_id = $1 AND account_code = '4000'`, f.tenantID)
	f.setting("layaway_keep_percent", "25")
	till.refused("no account to keep it on", "createLayaway", f.ask(nil), "Choose the income account")
	f.setting("layaway_keep_account_id", `"`+income+`"`)
	under := f.setAside("under the rule", nil)
	out := till.run("the first was promised all of it", "cancelLayaway", f.cancel(agreed, "cash", f.approve(agreed, 20)))
	require.Equal(t, []any{20.0, 0.0}, []any{out["refunded"], out["kept"]})
	f.exec(`UPDATE system_settings SET setting_value = '90' WHERE tenant_id = $1 AND setting_key = 'layaway_keep_percent'`, f.tenantID)
	out = till.run("a quarter stays", "cancelLayaway", f.cancel(under, "cash", f.approve(under, 15)))
	require.Equal(t, []any{15.0, 5.0}, []any{out["refunded"], out["kept"]})
	require.InDelta(t, -5, f.byAccount("kept")["4000"], 1e-9)
	f.wantMoney("nothing owed", under, 0, 0, "unpaid")
	f.wantStock("all back", f.lamp, 8, 0)

	// The cashier's words about a customer go when the customer is erased, also
	// where the money was kept for them.
	said := func() float64 {
		return f.number(`SELECT ((SELECT COUNT(*) FROM layaways WHERE tenant_id = $1 AND cancel_reason ILIKE '%her mind%')
			+ (SELECT COUNT(*) FROM deposit_uses WHERE tenant_id = $1 AND reason ILIKE '%her mind%'))::float8`, f.tenantID)
	}
	require.Equal(t, 4.0, said())
	owner := uuid.NewString()
	f.exec(`INSERT INTO workspace_members (id, tenant_id, email, full_name, status) VALUES ($1::uuid, $2, $1 || '@example.test', 'Owner', 'active')`, owner, f.tenantID)
	privacy := personaldata.New(testutil.Config(), f.db, f.deps.TxMgr, f.port)
	asOwner := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: owner, Role: "owner"})
	request, err := privacy.Create(asOwner, personaldata.NewRequest{PersonKind: pluginkit.PersonCustomer, PersonID: f.customer, Kind: personaldata.KindErase})
	f.must("ask to erase", err)
	_, err = privacy.Erase(asOwner, request.ID, "")
	f.must("erase", err)
	require.Zero(t, said())
	require.InDelta(t, -5, f.byAccount("erased")["4000"], 1e-9, "the books stay as they were")
}

// Two tills reach for the last goods, collect the same ones, or cancel what
// another collects: each happens once.
func TestLayawaysAtOnce(t *testing.T) {
	f := newLayawayFixture(t, "Rush")
	both := func(calls ...func() int) (ok int) {
		t.Helper()
		codes := make([]int, len(calls))
		var wg sync.WaitGroup
		for i, call := range calls {
			wg.Add(1)
			go func() { defer wg.Done(); codes[i] = call() }()
		}
		wg.Wait()
		for _, code := range codes {
			if code == http.StatusOK {
				ok++
			}
		}
		return ok
	}
	call := func(name string, req m) func() int {
		return func() int { code, _ := f.cashierTill.post(name, req); return code }
	}
	six := m{"lines": []any{m{"product_id": f.lamp, "quantity": 6}}, "total": 150, "amount": 150}
	require.Equal(t, 1, both(call("createLayaway", f.ask(six)), call("createLayaway", f.ask(six))))
	f.wantStock("six of eight", f.lamp, 8, 6)
	order := f.text(`SELECT sales_order_id FROM layaways WHERE tenant_id = $1`, f.tenantID)
	f.receive(f.lamp, f.warehouse, 8, 10)
	same := f.ask(nil)
	require.Equal(t, 2, both(call("createLayaway", same), call("createLayaway", same)))
	require.Equal(t, 2.0, f.number(`SELECT COUNT(*)::float8 FROM layaways WHERE tenant_id = $1`, f.tenantID))
	f.wantStock("four more", f.lamp, 16, 10)

	require.Equal(t, 2, both(call("collectLayaway", f.atTill(order, nil)), call("collectLayaway", f.atTill(order, nil))))
	f.wantStock("collected once", f.lamp, 10, 4)
	require.Equal(t, 1.0, f.number(`SELECT COUNT(*)::float8 FROM invoices WHERE tenant_id = $1`, f.tenantID))

	third := f.setAside("third", m{"lines": []any{m{"product_id": f.lamp, "quantity": 1}}, "total": 25, "amount": 25})
	require.Equal(t, 1, both(call("collectLayaway", f.atTill(third, nil)), call("cancelLayaway", f.cancel(third, "cash", f.approve(third, 25)))))
	require.Zero(t, f.run("third", "getOrderDeposits", m{"sales_order_id": third})["held"])
}

// Setting goods aside and giving them back take their stock rows in id order,
// as a sale does, however the goods are listed: while another sale has the
// first row, neither already has the second.
func TestLayawayTakesStockRowsInOrder(t *testing.T) {
	f := newLayawayFixture(t, "Ordered")
	first, second := f.lamp, f.product("shade", 5, 8, m{"price": 25})
	if second < first {
		first, second = second, first
	}
	row := func(tx pgx.Tx, product, wait string) error {
		_, err := tx.Exec(f.ctx, `SELECT 1 FROM stock_levels WHERE tenant_id=$1 AND company_id=$2 AND product_id=$3 FOR UPDATE `+wait, f.tenantID, f.companyID, product)
		return err
	}
	blocked := func(step string, call func() (int, m)) m {
		tx, err := f.db.Begin(f.ctx)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(f.ctx) }()
		require.NoError(t, row(tx, first, ""))
		var pid int
		require.NoError(t, tx.QueryRow(f.ctx, "SELECT pg_backend_pid()").Scan(&pid))
		type answer struct {
			code int
			body m
		}
		done := make(chan answer, 1)
		go func() {
			code, body := call()
			done <- answer{code, body}
		}()
		require.Eventually(t, func() bool {
			var waiting bool
			require.NoError(t, f.db.QueryRow(f.ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))", pid).Scan(&waiting))
			return waiting
		}, 4*time.Second, 10*time.Millisecond, "%s waits for the first row", step)
		require.NoError(t, row(tx, second, "NOWAIT"), "%s already has the second row", step)
		require.NoError(t, tx.Rollback(f.ctx))
		got := <-done
		require.Equal(t, http.StatusOK, got.code, "%s: %v", step, got.body)
		return got.body
	}
	made := blocked("setting aside", func() (int, m) {
		return f.cashierTill.post("createLayaway", f.ask(m{
			"lines": []any{m{"product_id": second, "quantity": 1}, m{"product_id": first, "quantity": 1}}, "total": 50, "amount": 10,
		}))
	})
	order := made["order"].(m)["sales_order_id"].(string)
	cancel := f.cancel(order, "cash", f.approve(order, 10))
	blocked("giving back", func() (int, m) { return f.cashierTill.post("cancelLayaway", cancel) })
	f.wantStock("first back", first, 8, 0)
	f.wantStock("second back", second, 8, 0)
	require.Zero(t, f.drawer())
}

// The till finds what it can take money for by number, name or phone, the goods
// to be collected first at the top, and no order of another company.
func TestTillFindsOrders(t *testing.T) {
	f := newLayawayFixture(t, "Finder")
	f.exec(`UPDATE customers SET phone = '+201001234567' WHERE id = $1`, f.customer)
	quotation := func(status string) string {
		row, err := f.sales.Quotations().Create(f.scope, map[string]any{"customer_id": f.customer, "deposit_percent": 50, "items": []any{orderLine(f.lamp, 1, 25)}})
		f.must("quotation", err)
		id := row["id"].(string)
		f.exec(`UPDATE quotations SET status = $2 WHERE id = $1`, id, status)
		return id
	}
	quoted := quotation("accepted")
	quotation("draft")
	plain := f.order(true, nil, orderLine(f.lamp, 1, 25))
	asks := f.order(false, m{"deposit_amount": 5}, orderLine(f.lamp, 1, 25))
	f.take("ten percent", plain, 2.5, nil)
	soon := f.setAside("soon", m{"lines": []any{m{"product_id": f.lamp, "quantity": 1}}, "total": 25, "amount": 5, "collect_by": time.Now().UTC().AddDate(0, 0, 3).Format(time.DateOnly)})
	later := f.setAside("later", m{"lines": []any{m{"product_id": f.lamp, "quantity": 1}}, "total": 25, "amount": 5})
	f.exec(`UPDATE layaways SET collect_by = CURRENT_DATE - 5 WHERE sales_order_id = $1`, soon)

	find := func(extra m) (ids []string, rows []any) {
		t.Helper()
		req := m{"register_id": f.register}
		for k, v := range extra {
			req[k] = v
		}
		rows, _ = f.cashierTill.run("find", "findTillOrders", req)["items"].([]any)
		for _, row := range rows {
			ids = append(ids, row.(m)["id"].(string))
		}
		return ids, rows
	}
	ids, rows := find(nil)
	require.Equal(t, []string{soon, later}, ids[:2])
	require.ElementsMatch(t, []string{soon, later, asks, quoted}, ids)
	require.Equal(t, []any{true, 5.0, 20.0, 25.0}, []any{rows[0].(m)["late"], rows[0].(m)["paid"], rows[0].(m)["left_to_pay"], rows[0].(m)["total"]})
	ids, _ = find(m{"layaways": true})
	require.Equal(t, []string{soon, later}, ids)
	ids, _ = find(m{"query": "1001234567"})
	require.ElementsMatch(t, []string{soon, later, asks, quoted, plain}, ids)
	ids, rows = find(m{"query": f.row("SalesOrder", plain)["order_number"]})
	require.Equal(t, []string{plain}, ids)
	require.Equal(t, 22.5, rows[0].(m)["left_to_pay"])
	ids, _ = find(m{"query": "%"})
	require.Empty(t, ids)

	opened := f.cashierTill.run("open", "getTillOrder", m{"register_id": f.register, "sales_order_id": soon})
	require.Equal(t, true, opened["order"].(m)["layaway"].(m)["late"])
	line := opened["lines"].([]any)[0].(m)
	require.Equal(t, []any{"lamp", 1.0, 25.0, 1.0}, []any{line["name"], line["quantity"], line["total"], line["to_collect"]})
	f.cashierTill.refused("give more time", "changeLayawayDate", m{"sales_order_id": soon, "collect_by": "2099-01-01"}, "insufficient permissions")
	moved := f.run("give more time", "changeLayawayDate", m{"sales_order_id": soon, "collect_by": "2099-01-01"})
	require.Equal(t, []any{"2099-01-01", false}, []any{moved["order"].(m)["layaway"].(m)["collect_by"], moved["order"].(m)["layaway"].(m)["late"]})
	f.refused("an ordinary order", "changeLayawayDate", m{"sales_order_id": plain, "collect_by": "2099-01-01"}, "not set aside")

	other := newLayawayFixture(t, "Elsewhere")
	require.Empty(t, other.run("find", "findTillOrders", m{"register_id": other.register})["items"])
	other.refused("open", "getTillOrder", m{"register_id": other.register, "sales_order_id": soon}, "not found")
	other.cashierTill.refused("collect", "collectLayaway", other.atTill(soon, nil), "not found")
	rls := testutil.OpenIntegrationRLSDBPool(t, f.ctx)
	for scope, want := range map[context.Context]float64{f.scope: 2, other.scope: 0} {
		var seen float64
		require.NoError(t, rls.QueryRow(scope, `SELECT COUNT(*)::float8 FROM layaways`).Scan(&seen))
		require.Equal(t, want, seen)
	}
}

func TestLayawayIsOffByDefault(t *testing.T) {
	f := newDepositFixture(t, "Off")
	lamp := f.product("lamp", 10, 8, map[string]any{"price": 25})
	f.refused("off", "quoteLayaway", m{"register_id": f.register, "session_id": f.session, "customer_id": f.customer, "lines": []any{m{"product_id": lamp, "quantity": 1}}}, "is off")
	require.Equal(t, false, f.run("find", "findTillOrders", m{"register_id": f.register})["layaway_on"])
}
