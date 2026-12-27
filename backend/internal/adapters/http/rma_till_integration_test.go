//go:build integration

package http_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// tillRma is an rmaFixture with an open register session.
type tillRma struct {
	*rmaFixture
	register, session string
	drawer            *returnCashOps
}

func newTillRma(t *testing.T, name string) *tillRma {
	t.Helper()
	return newTillRmaAs(t, name, permissiveIntegrationAuthPort{})
}

// newTillRmaAs makes the till's return rules ask who for permission.
func newTillRmaAs(t *testing.T, name string, who plugincaps.AuthorizationPort) *tillRma {
	t.Helper()
	f := &tillRma{rmaFixture: newRmaFixture(t, name), drawer: &returnCashOps{}}
	pool := f.db.(*pgxpool.Pool)
	reg := f.deps.Registry
	reg.Register(plugincaps.CapPOSLookup, integrationPOSLookup(pool, f.port))
	reg.Register(plugincaps.CapWorkflow, integrationWorkflowPort{})
	reg.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(f.port, pool))
	reg.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	reg.Register(plugincaps.CapPOSSessionOps, f.drawer)
	reg.Register(plugincaps.CapCustomerCredit, plugincaps.CustomerCreditPort(customersservice.NewService(f.deps)))
	rules := f.deps
	rules.Registry = newIntegrationRegistryAs(f.port, who)
	rules.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(f.port, pool))
	rules.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
	reg.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(rules))
	f.register = f.create("Register", m{"name": "Till 1", "status": "open", "warehouse_id": f.warehouse})
	cashier := f.create("Employee", m{"first_name": "Till", "last_name": "Person", "full_name": "Till Person"})
	f.session = f.create("CashierSession", m{"register_id": f.register, "cashier_id": cashier, "status": "open", "opening_balance": 0})
	return f
}

func (f *tillRma) sell(product string, quantity, price int64) string {
	f.t.Helper()
	total := decimal.NewFromInt(quantity * price)
	sale, err := f.sales.ProcessSaleTransaction(f.scope, salestypes.ProcessSaleRequest{
		SessionID: f.session, RegisterID: f.register, WarehouseID: f.warehouse, CustomerID: f.customer,
		TenantID: f.tenantID, CompanyID: f.companyID, IdempotencyKey: uuid.NewString(),
		Items:         []salestypes.ProcessSaleItem{{ProductID: product, Quantity: float64(quantity), UnitPrice: decimal.NewFromInt(price), LineTotal: total}},
		PaymentMethod: "cash", Subtotal: total, Total: total, AmountReceived: total,
	})
	f.must("sell", err)
	return sale.SaleID
}

// What was sold at the till is returned by the till's own return: the drawer
// pays the refund, the scrapped unit leaves stock as a loss, and store credit
// goes to the customer.
func TestReturnRequestOfATillSale(t *testing.T) {
	f := newTillRma(t, "RmaTill")
	lamp := f.product("lamp", 4, 10, m{"price": 10})
	sale := f.sell(lamp, 4, 10)
	clerk := f.as(f.clerk)
	source := clerk.run("read the sale", "getRmaSource", m{"sale_id": sale})
	if outcomes := source["outcomes"].([]any); len(outcomes) != 2 || outcomes[1] != "store_credit" {
		t.Fatalf("outcomes = %v", outcomes)
	}
	id, items := f.approved(m{"sale_id": sale}, m{"line": 0, "quantity": 2})
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "new", "restock", nil), rmaPart(1, "damaged", "scrap", nil))}})
	clerk.refused("replace it", "settleRmaRequest", m{"id": id, "outcome": "replacement"}, "exchanged at the till")
	settle := m{"id": id, "outcome": "refund", "restocking_fee_percent": 5, "register_id": f.register, "session_id": f.session}
	closed := clerk.run("refund it", "settleRmaRequest", settle)["request"].(map[string]any)
	if closed["return_id"] == nil || conv.ToFloat64(closed["credited_total"]) != 19 || conv.ToFloat64(closed["restocking_fee"]) != 1 || closed["credit_note_id"] != nil {
		t.Fatalf("closed = %v", closed)
	}
	if len(f.drawer.calls) != 1 || f.drawer.calls[0].Amount != 19 {
		t.Fatalf("drawer paid %+v, want 19 once", f.drawer.calls)
	}
	f.wantStock("refunded", lamp, 7, 0)
	if f.accountNet("5200") != 4 {
		t.Fatalf("scrapped = %v, want 4", f.accountNet("5200"))
	}
	if again := clerk.run("refund again", "settleRmaRequest", settle); again["already_settled"] != true || len(f.drawer.calls) != 1 {
		t.Fatalf("again = %v, drawer %+v", again, f.drawer.calls)
	}
	clerk.refused("reopen a refund", "reopenRmaRequest", m{"id": id, "reason": "mistake"}, "is final")

	second, items := f.approved(m{"sale_id": sale}, m{"line": 0, "quantity": 1})
	clerk.run("receive", "receiveRmaRequest", m{"id": second, "lines": []any{arrived(items[0], rmaPart(1, "new", "restock", nil))}})
	clerk.run("give store credit", "settleRmaRequest", m{"id": second, "outcome": "store_credit"})
	if credit := conv.ToFloat64(f.row("Customer", f.customer)["store_credit_balance"]); credit != 10 {
		t.Fatalf("store credit = %v, want 10", credit)
	}
	f.wantStock("store credit", lamp, 8, 0)
}

// A set sold at the till is scrapped as what it was made of when it was sold,
// whatever goes into it since.
func TestReturnRequestOfASetSoldAtTheTill(t *testing.T) {
	f := newTillRma(t, "RmaTillSet")
	cup, tray := f.product("cup", 2, 20, nil), f.product("tray", 5, 10, nil)
	set := f.create("Product", m{"name": "tea set", "sku": "SET", "product_type": "bundle", "price": 40})
	f.madeOf(set, map[string]float64{cup: 4, tray: 1})
	sale := f.sell(set, 2, 40)
	f.madeOf(set, map[string]float64{cup: 1})
	id, items := f.approved(m{"sale_id": sale}, m{"line": 0, "quantity": 2})
	clerk := f.as(f.clerk)
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "new", "restock", nil), rmaPart(1, "damaged", "scrap", nil))}})
	clerk.run("refund it", "settleRmaRequest", m{"id": id, "outcome": "refund", "register_id": f.register, "session_id": f.session})
	f.wantStock("one set back", cup, 16, 0)
	f.wantStock("one set back", tray, 9, 0)
	if f.accountNet("5200") != 13 {
		t.Fatalf("scrapped = %v, want the 13 one set cost", f.accountNet("5200"))
	}
}

// The return window is measured to the day the customer asked: goods that
// take weeks to arrive are not late.
func TestReturnRequestKeepsTheDayItWasAsked(t *testing.T) {
	f := newTillRma(t, "RmaWindow")
	lamp := f.product("lamp", 4, 10, m{"price": 10})
	sale := f.sell(lamp, 2, 10)
	id, items := f.approved(m{"sale_id": sale}, m{"line": 0, "quantity": 1})
	clerk := f.as(f.clerk)
	clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "new", "restock", nil))}})
	settle := m{"id": id, "outcome": "store_credit"}
	_, err := f.db.Exec(f.ctx, `UPDATE cashier_sessions SET opened_at = now() - interval '80 days' WHERE id = $1`, f.session)
	f.must("backdate the session", err)
	_, err = f.db.Exec(f.ctx, `UPDATE sales SET sale_date = now() - interval '70 days', created_at = now() - interval '70 days' WHERE id = $1`, sale)
	f.must("backdate the sale", err)
	clerk.refused("asked too late", "settleRmaRequest", settle, "window")
	_, err = f.db.Exec(f.ctx, `UPDATE rma_requests SET submitted_at = $2 WHERE id = $1`, id, time.Now().AddDate(0, 0, -40))
	f.must("backdate the request", err)
	clerk.run("asked in time", "settleRmaRequest", settle)
	f.wantStock("settled", lamp, 9, 0)
}

// Goods sent back over a change of mind keep the store's fee. A clerk may not
// let it go, and is told so; a manager who settles for 0 does, and the request
// says what was kept.
func TestReturnRequestKeepsOrWaivesTheStoreFee(t *testing.T) {
	who := &tillPerson{}
	f := newTillRmaAs(t, "RmaFee", who)
	lamp := f.product("lamp", 4, 10, m{"price": 100})
	sale := f.sell(lamp, 3, 100)
	_, err := f.db.Exec(f.ctx, `UPDATE cashier_sessions SET opened_at = now() - interval '40 days' WHERE id = $1`, f.session)
	f.must("backdate the session", err)
	_, err = f.db.Exec(f.ctx, `UPDATE sales SET sale_date = now() - interval '30 days', created_at = now() - interval '30 days' WHERE id = $1`, sale)
	f.must("backdate the sale", err)
	clerk := f.as(f.clerk)
	settled := func(fee any) m {
		id, items := f.approved(m{"sale_id": sale, "reason": "Changed mind"}, m{"line": 0, "quantity": 1})
		clerk.run("receive", "receiveRmaRequest", m{"id": id, "lines": []any{arrived(items[0], rmaPart(1, "new", "restock", nil))}})
		body := m{"id": id, "outcome": "store_credit"}
		if fee != nil {
			body["restocking_fee_percent"] = fee
		}
		return body
	}
	kept := func(what string, body m, percent, fee float64) {
		t.Helper()
		row := clerk.run(what, "settleRmaRequest", body)["request"].(map[string]any)
		if conv.ToFloat64(row["restocking_fee_percent"]) != percent || conv.ToFloat64(row["restocking_fee"]) != fee || conv.ToFloat64(row["credited_total"]) != 100-fee {
			t.Fatalf("%s: %v%% %v credited %v, want %v%% %v", what, row["restocking_fee_percent"], row["restocking_fee"], row["credited_total"], percent, fee)
		}
	}
	who.cashier = true
	waived := settled(0)
	clerk.refused("a clerk lets the fee go", "settleRmaRequest", waived, "15% restocking fee")
	kept("nothing said", settled(nil), 15, 15)
	who.cashier = false
	kept("a manager lets the fee go", waived, 0, 0)
}
