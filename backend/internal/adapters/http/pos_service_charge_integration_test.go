//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	returnsmodule "github.com/LinearBits/linear-erp/internal/modules/returns"
	salesmodule "github.com/LinearBits/linear-erp/internal/modules/sales"
	salesservice "github.com/LinearBits/linear-erp/internal/modules/sales/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/integfixtures"
)

func (f tillFixture) posSetting(t *testing.T, companyID, key, value string) {
	t.Helper()
	id := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO system_settings (id, tenant_id, company_id, category, setting_key, setting_value) VALUES ($1, $2, $3, 'pos', $4, $5::jsonb)`,
		id, f.tenantID, companyID, key, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.db.Exec(context.WithoutCancel(f.ctx), `DELETE FROM system_settings WHERE id = $1`, id); err != nil {
			t.Error(err)
		}
	})
}

// salesTax charges rate percent on everything the company sells without a rate of its own.
func (f tillFixture) salesTax(t *testing.T, rate float64) {
	t.Helper()
	rule := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound)
		SELECT $1, tenant_id, company_id, id, 'VAT', $3, 1, false FROM tax_zones WHERE company_id = $2 AND is_default`, rule, f.companyID, rate); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.db.Exec(context.WithoutCancel(f.ctx), `UPDATE tax_rules SET is_active = false, deleted_at = now() WHERE id = $1`, rule); err != nil {
			t.Error(err)
		}
	})
}

// TestPOSServiceChargeIntegration rings up table-service orders: the charge is
// the server's own, on the goods after discounts, only for the order types the
// company chose; it is taxed, posts to its own income account, is booked once,
// and comes back with a return or a void.
func TestPOSServiceChargeIntegration(t *testing.T) {
	till := newTillFixture(t)
	db, ctx, scoped, sales := till.db, till.ctx, till.scoped, till.services.sales
	seedSaleJournalChart(ctx, t, db, till.tenantID, till.companyID, []saleJournalAccount{
		{"2200", "Sales Tax Payable", "liability", "sales_tax_payable"},
		{"4110", "Service Charge Income", "revenue", "service_charge_revenue"},
		{"4300", "Sales Returns", "revenue", "sales_returns"},
	})
	till.salesTax(t, 5)
	plate, drink := till.product(t, "Plate", 50), till.product(t, "Drink", 50)

	// 100.00 of goods less 10.00: a 10% charge is 9.00, and 5% tax 4.95.
	order := func(orderType string, charge *float64) salestypes.ProcessSaleRequest {
		req := till.cashSale(50, plate, drink)
		req.OrderType, req.Discount = orderType, decimal.NewFromInt(10)
		req.Tax, req.Total = decimal.NewFromFloat(4.5), decimal.NewFromFloat(94.5)
		if charge != nil {
			amount := decimal.NewFromFloat(*charge)
			req.ServiceCharge = &amount
			req.Tax = decimal.NewFromInt(90).Add(amount).Mul(decimal.NewFromFloat(0.05)).Round(2)
			req.Total = decimal.NewFromInt(90).Add(amount).Add(req.Tax)
		}
		req.AmountReceived = req.Total
		return req
	}
	nine, none := 9.0, 0.0
	refused := func(req salestypes.ProcessSaleRequest, want string) {
		t.Helper()
		if _, err := sales.ProcessSaleTransaction(scoped, req); err == nil || !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), want) {
			t.Fatalf("sale = %v, want a refusal that says %q", err, want)
		}
	}
	book := func(req salestypes.ProcessSaleRequest) *salestypes.ProcessSaleResponse {
		t.Helper()
		res, err := sales.ProcessSaleTransaction(scoped, req)
		if err != nil {
			t.Fatalf("sale: %v", err)
		}
		return res
	}
	type row struct {
		orderType                      string
		subtotal, discount, tax, total float64
		items                          []map[string]any
	}
	saleRow := func(id string) row {
		t.Helper()
		var out row
		var items []byte
		if err := db.QueryRow(ctx, `SELECT COALESCE(order_type, ''), subtotal::float8, discount::float8, tax::float8, total::float8, items FROM sales WHERE id = $1 AND tenant_id = $2`,
			id, till.tenantID).Scan(&out.orderType, &out.subtotal, &out.discount, &out.tax, &out.total, &items); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(items, &out.items); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// Nothing is charged until the company sets a percentage; the type is kept.
	refused(order("dine_in", &nine), "service charge on this order is 0.00")
	refused(order("drive_through", nil), "order_type must be")
	if got := saleRow(book(order("dine_in", nil)).SaleID); got.orderType != "dine_in" || got.total != 94.5 || len(got.items) != 2 {
		t.Fatalf("dine-in sale without a charge = %+v", got)
	}

	till.posSetting(t, till.companyID, "service_charge_pct", "10")
	// The till tests share a company, and another one may have charged there.
	if _, err := db.Exec(ctx, `UPDATE products SET sku = id WHERE tenant_id = $1 AND sku = 'SYS-SERVICE-CHARGE'`, till.tenantID); err != nil {
		t.Fatal(err)
	}
	chargeProducts := func() float64 {
		t.Helper()
		return posMoneyScalar(ctx, t, db, `SELECT count(*)::float8 FROM products WHERE tenant_id = $1 AND company_id = $2 AND sku = 'SYS-SERVICE-CHARGE'`, till.tenantID, till.companyID)
	}
	// Asking whether a discount needs a manager books nothing, the charge's product included.
	if _, err := sales.(interface {
		CheckSaleApproval(context.Context, salestypes.ProcessSaleRequest) (*salesservice.SaleApprovalCheck, error)
	}).CheckSaleApproval(scoped, order("dine_in", &nine)); err != nil || chargeProducts() != 0 {
		t.Fatalf("asking for an approval added %v products, %v", chargeProducts(), err)
	}
	otherCompany := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Other till company', 'USD')`, otherCompany, till.tenantID); err != nil {
		t.Fatal(err)
	}
	till.posSetting(t, otherCompany, "service_charge_pct", "50")

	// Two tills charge the company's first orders at once: one system product.
	first := make([]*salestypes.ProcessSaleResponse, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range first {
		wg.Go(func() { first[i], errs[i] = sales.ProcessSaleTransaction(scoped, order("dine_in", &nine)) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || first[0].SaleID == first[1].SaleID {
		t.Fatalf("two orders at once: %v, %v", errs[0], errs[1])
	}
	if n := chargeProducts(); n != 1 {
		t.Fatalf("%v service charge products, want 1", n)
	}

	refused(order("dine_in", nil), "service charge on this order is 9.00")
	refused(order("dine_in", &none), "service charge on this order is 9.00")
	refused(order("takeaway", &nine), "service charge on this order is 0.00")
	refused(order("", &nine), "needs the sale's order_type")
	line := order("dine_in", nil)
	line.Items[0].IsServiceCharge = true
	refused(line, "not as a line")
	short := order("dine_in", &nine)
	short.Total = short.Total.Sub(decimal.NewFromInt(1))
	refused(short, "Total does not match")
	if got := saleRow(book(order("takeaway", nil)).SaleID); got.orderType != "takeaway" || got.total != 94.5 {
		t.Fatalf("takeaway sale = %+v", got)
	}
	if got := saleRow(book(order("", nil)).SaleID); got.orderType != "" || got.total != 94.5 {
		t.Fatalf("sale without an order type = %+v", got)
	}

	req := order("dine_in", &nine)
	sold := book(req)
	got := saleRow(sold.SaleID)
	if got.orderType != "dine_in" || got.subtotal != 109 || got.discount != 10 || got.tax != 4.95 || got.total != 103.95 {
		t.Fatalf("charged sale = %+v", got)
	}
	if n := len(got.items); n != 3 || got.items[2]["is_service_charge"] != true || got.items[2]["product_name"] != "Service charge 10%" {
		t.Fatalf("items = %v", got.items)
	}
	journal := func(ref string) map[string]float64 {
		t.Helper()
		return saleJournalNet(ctx, t, db, till.tenantID, till.companyID, ref)
	}
	if posted, want := journal("sale:"+sold.SaleID), (map[string]float64{"1000": 103.95, "2200": -4.95, "4000": -90, "4110": -9}); !maps.Equal(posted, want) {
		t.Fatalf("journal = %v, want %v", posted, want)
	}
	if again := book(req); !again.WasIdempotent || again.SaleID != sold.SaleID {
		t.Fatalf("the same order again = %+v, want sale %s", again, sold.SaleID)
	}

	// An offline order was paid with the percentage the till knew.
	queued := time.Now().Add(-time.Hour)
	twelve := 10.8
	offline := order("dine_in", &twelve)
	offline.QueuedAt = &queued
	if _, err := db.Exec(ctx, `UPDATE cashier_sessions SET opened_at = $2 WHERE id = $1`, till.session, queued.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	kept := book(offline)
	if row := saleRow(kept.SaleID); row.total != 105.84 || row.items[2]["product_name"] != "Service charge" {
		t.Fatalf("offline order = %+v", row)
	}
	if n := posMoneyScalar(ctx, t, db, `SELECT count(*)::float8 FROM audit_logs WHERE tenant_id = $1 AND action ILIKE '%offline_service_charge_kept%' AND entity_id = $2`, till.tenantID, kept.SaleID); n != 1 {
		t.Fatalf("%v audit rows for the charge kept, want 1", n)
	}
	ninetyOne := 91.0
	tooMuch := order("dine_in", &ninetyOne)
	tooMuch.QueuedAt = &queued
	refused(tooMuch, "more than the goods")

	t.Run("the charge is returned as its own line", func(t *testing.T) {
		deps := till.services.deps
		deps.Registry.Register(plugincaps.CapSalesLookup, salesmodule.NewSalesLookupPort(till.services.crud, db))
		deps.Registry.Register(plugincaps.CapSalesPolicy, salesmodule.NewPolicyPort())
		deps.Registry.Register(plugincaps.CapPOSSessionOps, &returnCashOps{})
		deps.Registry.Register(plugincaps.CapReturnsProcess, returnsmodule.NewReturnsProcessPort(deps))
		returner := sales.(interface {
			ProcessReturn(context.Context, salesservice.ProcessReturnRequest) (*salesservice.ProcessReturnResponse, error)
		})
		request := func() salesservice.ProcessReturnRequest {
			return salesservice.ProcessReturnRequest{
				SaleID: sold.SaleID, IdempotencyKey: uuid.NewString(), RegisterID: till.register, SessionID: till.session,
				Items: []salesservice.ProcessReturnItem{{ProductID: got.items[2]["product_id"].(string), Quantity: 1, Reason: "defective"}},
			}
		}
		out, err := returner.ProcessReturn(scoped, request())
		if err != nil {
			t.Fatal(err)
		}
		if out.NetRefund != 9.45 || out.JournalStatus != "posted" {
			t.Fatalf("return = %+v, want 9.45 back", out)
		}
		if posted, want := journal("return:"+out.ReturnID), (map[string]float64{"1000": -9.45, "2200": 0.45, "4110": 9}); !maps.Equal(posted, want) {
			t.Fatalf("return journal = %v, want %v: the charge comes back out of its own income account", posted, want)
		}
		if _, err := returner.ProcessReturn(scoped, request()); err == nil {
			t.Fatal("the service charge was refunded twice")
		}
	})

	t.Run("through the till's API, and read back", func(t *testing.T) {
		registry := functions.NewRegistry()
		integfixtures.WireCheckoutCommands(registry, sales)
		handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
			Repo: repository.NewPostgresEntityRepository(db), Registry: registry, Authz: permissiveIntegrationAuthPort{},
		})
		if err != nil {
			t.Fatal(err)
		}
		routes := testutil.NewIntegrationScopeMiddleware(till.tenantID, till.companyID, "it-till-user", "tenant_admin")(handler.Routes())
		body := map[string]any{
			"session_id": till.session, "register_id": till.register, "warehouse_id": testutil.SaleFixtureWarehouseID,
			"idempotency_key": uuid.NewString(), "payment_method": "cash", "order_type": "dine_in", "service_charge": 5,
			"items":    []map[string]any{{"product_id": plate, "quantity": 1, "unit_price": 50, "line_total": 50}},
			"subtotal": 50, "tax": 2.75, "total": 57.75, "amount_received": 57.75,
		}
		sale := decodeFunctionData(t, doFunctionPostIT(t, routes, "/processSaleTransaction", body), "processSaleTransaction")
		stored, err := till.services.crud.Get(scoped, "Sale", fmt.Sprint(sale["sale_id"]))
		if err != nil || stored["order_type"] != "dine_in" {
			t.Fatalf("stored sale = %v, %v", stored["order_type"], err)
		}
		body["idempotency_key"], body["service_charge"] = uuid.NewString(), 4
		if res := doFunctionPostIT(t, routes, "/processSaleTransaction", body); res.Code != http.StatusUnprocessableEntity ||
			!strings.Contains(res.Body.String(), `"reason":"service_charge_changed"`) || !strings.Contains(res.Body.String(), `"service_charge":5`) {
			t.Fatalf("a charge the till had wrong: HTTP %d %s", res.Code, res.Body.String())
		}
	})

	t.Run("prices that include tax, and a charge that is not taxed", func(t *testing.T) {
		inclusive := func(on bool) {
			if _, err := db.Exec(context.WithoutCancel(ctx), `UPDATE companies SET prices_include_tax = $2 WHERE id = $1`, till.companyID, on); err != nil {
				t.Error(err)
			}
		}
		inclusive(true)
		t.Cleanup(func() { inclusive(false) })
		// 90.00 and the 9.00 charge both hold their tax: 4.29 + 0.43 (each line on its own).
		req := order("dine_in", &nine)
		req.Tax, req.Total, req.AmountReceived = decimal.NewFromFloat(4.71), decimal.NewFromInt(99), decimal.NewFromInt(99)
		row := saleRow(book(req).SaleID)
		if row.total != 99 || fmt.Sprint(row.items[2]["tax_total"]) != "0.43" {
			t.Fatalf("sale at prices with tax = %+v", row)
		}
		inclusive(false)

		till.posSetting(t, till.companyID, "service_charge_taxed", "false")
		req = order("dine_in", &nine)
		req.Tax, req.Total, req.AmountReceived = decimal.NewFromFloat(4.5), decimal.NewFromFloat(103.5), decimal.NewFromFloat(103.5)
		if row := saleRow(book(req).SaleID); row.total != 103.5 || row.tax != 4.5 {
			t.Fatalf("sale with an untaxed charge = %+v", row)
		}

		// The charge stopped being taxed while a till was offline: its customers
		// already paid the tax on it, and the order must still be booked as paid.
		req = order("dine_in", &nine)
		req.QueuedAt = &queued
		if row := saleRow(book(req).SaleID); row.total != 103.95 || row.tax != 4.95 {
			t.Fatalf("offline order with a charge taxed as it was = %+v", row)
		}
		online := order("dine_in", &nine)
		refused(online, "Total does not match")
	})

	t.Run("a void takes it all back", func(t *testing.T) {
		if _, err := sales.VoidSale(scoped, salestypes.VoidSaleRequest{SaleID: first[0].SaleID, Reason: "wrong table"}); err != nil {
			t.Fatal(err)
		}
		want := journal("sale:" + first[0].SaleID)
		for code := range want {
			want[code] = -want[code]
		}
		if voided := journal("sale_void:" + first[0].SaleID); len(voided) == 0 || !maps.Equal(voided, want) {
			t.Fatalf("void journal = %v, want %v", voided, want)
		}
	})

	assertCompanyJournalsBalance(ctx, t, db, till.tenantID, till.companyID)
}

// TestPOSKitchenOrderTypeIntegration keeps an order's type on its kitchen
// ticket and hands the till the printers and the charge the company set.
func TestPOSKitchenOrderTypeIntegration(t *testing.T) {
	till := newTillFixture(t)
	kitchen := till.pos.(*posservice.DefaultService)
	plate := till.product(t, "Kitchen Plate", 20)
	fire := func(ctx context.Context, orderType string) (map[string]any, error) {
		out, err := kitchen.FireKitchenTicket(ctx, posservice.FireKitchenTicketRequest{
			RegisterID: till.register, SessionID: till.session, TableLabel: "", OrderType: orderType, Station: "bar",
			Items: []posservice.FireKitchenTicketItemInput{{ProductID: plate, ProductName: "Kitchen Plate", Quantity: 2}},
		})
		if err != nil {
			return nil, err
		}
		return out["ticket"].(map[string]any), nil
	}
	if _, err := fire(till.scoped, "drive_through"); err == nil || !strings.Contains(err.Error(), "order_type must be") {
		t.Fatalf("an unknown order type = %v", err)
	}
	delivery, err := fire(till.scoped, "delivery")
	if err != nil {
		t.Fatal(err)
	}
	untyped, err := fire(till.scoped, "")
	if err != nil {
		t.Fatal(err)
	}
	active := func(ctx context.Context) map[string]any {
		t.Helper()
		out, err := kitchen.GetActiveKitchenTickets(ctx, posservice.GetActiveKitchenTicketsRequest{Station: "bar"})
		if err != nil {
			t.Fatal(err)
		}
		types := map[string]any{}
		for _, ticket := range out["tickets"].([]map[string]any) {
			types[ticket["id"].(string)] = ticket["order_type"]
		}
		return types
	}
	if types := active(till.scoped); types[delivery["id"].(string)] != "delivery" || types[untyped["id"].(string)] != nil {
		t.Fatalf("order types on the kitchen display = %v", types)
	}
	stranger := tenant.WithScope(till.ctx, tenant.Scope{TenantID: till.tenantID, CompanyID: uuid.NewString(), UserID: "it-stranger", Role: "tenant_admin"})
	if types := active(stranger); len(types) != 0 {
		t.Fatalf("another company sees %v", types)
	}
	if _, err := fire(stranger, "delivery"); err == nil {
		t.Fatal("another company fired a ticket on this till")
	}

	config := func() map[string]any {
		t.Helper()
		out, err := kitchen.GetPosTerminalConfig(till.scoped, posservice.PosTerminalConfigRequest{RegisterID: till.register})
		if err != nil {
			t.Fatal(err)
		}
		return out.CompanySettings
	}
	before := config()
	if charge := before["service_charge"].(map[string]any); charge["pct"] != 0.0 || len(charge["order_types"].([]string)) != 0 || len(before["kitchen_printers"].(map[string]string)) != 0 {
		t.Fatalf("a company that set nothing gets %v", before)
	}
	till.posSetting(t, till.companyID, "kitchen_printer_bar", `"192.168.1.60"`)
	till.posSetting(t, till.companyID, "service_charge_pct", "12")
	till.posSetting(t, till.companyID, "service_charge_delivery", "true")
	after := config()
	charge := after["service_charge"].(map[string]any)
	if charge["pct"] != 12.0 || charge["taxed"] != true || !slices.Equal(charge["order_types"].([]string), []string{"dine_in", "delivery"}) ||
		!maps.Equal(after["kitchen_printers"].(map[string]string), map[string]string{"bar": "192.168.1.60"}) {
		t.Fatalf("till settings = %v", after)
	}
}
