//go:build integration

package http_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	inventorytypes "github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestOrderPromising holds open sales orders (lines as JSON on the order, the
// way the sales module stores them) against stock levels and purchase orders.
func TestOrderPromising(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	otherTenant, otherCompany := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Promising Tenant", "Promising Co")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, otherTenant, otherCompany, "Other Tenant", "Other Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"sales_orders", "stock_levels", "purchase_order_items", "purchase_orders", "products", "warehouses", "vendors"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = ANY($1)`, []string{tenantID, otherTenant})
		}
		for _, company := range []string{companyID, otherCompany} {
			_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, company)
		}
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = ANY($1)`, []string{tenantID, otherTenant})
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	noon := time.Now().UTC().Truncate(24 * time.Hour).Add(12 * time.Hour)
	in := func(days int) time.Time { return noon.AddDate(0, 0, days) }
	day := func(days int) string { return in(days).Format(time.DateOnly) }

	product := func(tenantOf, company, name, sku string) string {
		id := uuid.NewString()
		exec(`INSERT INTO products (id, tenant_id, company_id, name, sku, price) VALUES ($1, $2, $3, $4, $5, 10)`, id, tenantOf, company, name, sku)
		return id
	}
	stock := func(tenantOf, company, productID, warehouse string, onHand, reserved float64) {
		exec(`INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_reserved)
			VALUES ($1, $2, $3, $4, $5, $6::numeric, $7::numeric)`, uuid.NewString(), tenantOf, company, productID, warehouse, onHand, reserved)
	}
	warehouse := func(tenantOf, company, name string) string {
		id := uuid.NewString()
		exec(`INSERT INTO warehouses (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`, id, tenantOf, company, name)
		return id
	}
	order := func(tenantOf, company, number, status, customer string, delivery *time.Time, items string) string {
		id := uuid.NewString()
		exec(`INSERT INTO sales_orders (id, tenant_id, company_id, order_number, status, customer_name, delivery_date, order_date, items)
			VALUES ($1, $2, $3, $4, $5, $6, $7, now(), $8::jsonb)`, id, tenantOf, company, number, status, customer, delivery, items)
		return id
	}
	line := func(productID string, quantity string) string {
		return `{"product_id":"` + productID + `","product_name":"x","quantity":` + quantity + `,"unit_price":10}`
	}
	purchase := func(status string, expected *time.Time, productID string, quantity, received float64) {
		po, vendor := uuid.NewString(), uuid.NewString()
		exec(`INSERT INTO vendors (id, tenant_id, company_id, name, status, currency) VALUES ($1, $2, $3, 'Supplier ' || left($1, 8), 'active', 'USD')`, vendor, tenantID, companyID)
		exec(`INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, status, currency, total, expected_at)
			VALUES ($1, $2, $3, $4, $5, 'USD', 100, $6)`, po, tenantID, companyID, vendor, status, expected)
		exec(`INSERT INTO purchase_order_items (id, tenant_id, company_id, purchase_order_id, product_id, description, quantity, received_quantity, unit_price)
			VALUES ($1, $2, $3, $4, $5, 'Goods', $6::numeric, $7::numeric, 1)`, uuid.NewString(), tenantID, companyID, po, productID, quantity, received)
	}
	at := func(days int) *time.Time { v := in(days); return &v }

	north, south := warehouse(tenantID, companyID, "North"), warehouse(tenantID, companyID, "South")
	rice := product(tenantID, companyID, "Basmati rice", "R-1")
	salt := product(tenantID, companyID, "Sea salt", "S-1")
	oil := product(tenantID, companyID, "Olive oil", "O-1")
	// Rice: 10 across two warehouses (12 held, 2 set aside). 25 due in two
	// days, 10 the day after; 20 arrive in a week and 30 in two.
	stock(tenantID, companyID, rice, north, 8, 2)
	stock(tenantID, companyID, rice, south, 4, 0)
	first := order(tenantID, companyID, "SO-0001", "confirmed", "Nile Trading", at(2),
		`[`+line(rice, "25")+`,`+line(oil, "20")+`,{"description":"Delivery","quantity":1,"unit_price":5}]`)
	second := order(tenantID, companyID, "SO-0002", "processing", "Delta Foods", at(3), `[`+line(rice, "4")+`,`+line(rice, "6")+`]`)
	purchase("sent", at(7), rice, 30, 10)               // 20 still to come
	purchase("partially_received", at(14), rice, 30, 0) // 30
	purchase("draft", at(1), rice, 500, 0)              // not with a supplier
	purchase("sent", at(-3), rice, 40, 0)               // past its day
	purchase("sent", nil, rice, 60, 0)                  // no day
	// Salt: 4 in stock, 10 wanted with no delivery day, nothing on order.
	stock(tenantID, companyID, salt, north, 4, 0)
	third := order(tenantID, companyID, "SO-0003", "confirmed", "", nil, `[`+line(salt, "10")+`]`)
	// Oil: plenty.
	stock(tenantID, companyID, oil, north, 500, 0)
	// Not promises: awaiting approval, invoiced, cancelled.
	for _, status := range []string{"pending_approval", "invoiced", "cancelled"} {
		order(tenantID, companyID, "SO-X-"+status, status, "Nobody", at(1), `[`+line(rice, "999")+`]`)
	}
	// Another workspace.
	theirs := product(otherTenant, otherCompany, "Their product", "T-1")
	order(otherTenant, otherCompany, "SO-T", "confirmed", "Their customer", at(1), `[`+line(theirs, "5")+`]`)

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	registerIntegrationCorePorts(deps)
	reports := reportsservice.NewService(deps)
	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-sales", Role: "tenant_admin"})

	got, err := reports.GetOrderPromising(actx, reportsservice.OrderPromisingRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Incomplete || got.Truncated {
		t.Fatalf("promising = %+v", got)
	}
	if want := (reportsservice.PromisingSummary{OpenOrders: 3, OrdersAtRisk: 3, Products: 3, ProductsShort: 2, UnitsShort: 31}); got.Summary != want {
		t.Fatalf("summary = %+v, want %+v", got.Summary, want)
	}
	byProduct := map[string]reportsservice.PromisedProduct{}
	for _, p := range got.Products {
		byProduct[p.ProductID] = p
	}
	// Worst first: salt (nothing on order), then rice, then oil.
	if len(got.Products) != 3 || got.Products[0].ProductID != salt || got.Products[1].ProductID != rice || got.Products[2].ProductID != oil {
		t.Fatalf("product order = %+v", got.Products)
	}
	r := byProduct[rice]
	if r.Name != "Basmati rice" || r.SKU != "R-1" || r.Available != 10 || r.Committed != 35 || r.Incoming != 50 ||
		r.OverdueIncoming != 40 || r.UndatedIncoming != 60 || r.PromisableNow != 0 || r.Short != 25 || r.Unfilled != 0 {
		t.Fatalf("rice = %+v", r)
	}
	if len(r.Shortfalls) != 2 || r.Shortfalls[0].OrderID != first || r.Shortfalls[0].Number != "SO-0001" ||
		r.Shortfalls[0].CustomerName != "Nile Trading" || r.Shortfalls[0].Short != 15 || r.Shortfalls[0].CoveredOn != day(7) || r.Shortfalls[0].DaysLate != 5 {
		t.Fatalf("rice shortfalls = %+v", r.Shortfalls)
	}
	// The second order's two rice lines are one demand for 10, covered when
	// the second purchase order arrives.
	if r.Shortfalls[1].OrderID != second || r.Shortfalls[1].Quantity != 10 || r.Shortfalls[1].Short != 10 || r.Shortfalls[1].CoveredOn != day(14) {
		t.Fatalf("second order = %+v", r.Shortfalls[1])
	}
	if last := r.Timeline[len(r.Timeline)-1]; last.Day != day(14) || last.Balance != 25 || last.Promisable != 25 {
		t.Fatalf("rice in two weeks = %+v", last)
	}
	s := byProduct[salt]
	if s.Short != 6 || s.Unfilled != 6 || len(s.Shortfalls) != 1 || s.Shortfalls[0].CoveredOn != "" {
		t.Fatalf("salt = %+v", s)
	}
	if o := byProduct[oil]; o.Short != 0 || o.PromisableNow != 480 || len(o.Shortfalls) != 0 {
		t.Fatalf("oil = %+v", o)
	}

	// Orders at risk: the one with no delivery day first, then by day.
	if len(got.Orders) != 3 || got.Orders[0].OrderID != third || got.Orders[1].OrderID != first || got.Orders[2].OrderID != second {
		t.Fatalf("orders = %+v", got.Orders)
	}
	if o := got.Orders[0]; !o.Unfilled || o.CoveredOn != "" || o.Due != "" || o.Short != 6 || o.Lines != 1 {
		t.Fatalf("the salt order = %+v", o)
	}
	// The first order has rice short and oil covered: one line of two.
	if o := got.Orders[1]; o.Number != "SO-0001" || o.Lines != 2 || o.ShortLines != 1 || o.Short != 15 || o.CoveredOn != day(7) || o.DaysLate != 5 || o.Unfilled {
		t.Fatalf("the first order = %+v", o)
	}

	one, err := reports.GetOrderPromising(actx, reportsservice.OrderPromisingRequest{Limit: 1})
	if err != nil || !one.Truncated || len(one.Products) != 1 || one.Products[0].ProductID != salt || one.Summary.Products != 3 {
		t.Fatalf("limit 1 = %+v, %v", one, err)
	}
	if _, err := reports.GetOrderPromising(actx, reportsservice.OrderPromisingRequest{Limit: 201}); err == nil {
		t.Error("limit 201 was accepted")
	}
	other := tenant.WithScope(ctx, tenant.Scope{TenantID: otherTenant, CompanyID: otherCompany, UserID: "it-other", Role: "tenant_admin"})
	seen, err := reports.GetOrderPromising(other, reportsservice.OrderPromisingRequest{})
	if err != nil || seen.Summary.OpenOrders != 1 || len(seen.Products) != 1 || seen.Products[0].ProductID != theirs {
		t.Fatalf("the other workspace sees %+v, %v", seen, err)
	}
}

// What a confirmed order holds fills that order, and what it was invoiced for
// is no longer wanted.
func TestOrderPromisingCountsAConfirmedOrderOnce(t *testing.T) {
	f := newTradeFixture(t, "Promise Once")
	crate := f.product("Crate", 4, 10, nil)
	visit := f.create("Product", map[string]any{"name": "Visit", "sku": "VISIT", "product_type": "service", "track_inventory": false})
	reports := reportsservice.NewService(f.deps)
	position := func(step string) (reportsservice.PromisingSummary, reportsservice.PromisedProduct) {
		t.Helper()
		got, err := reports.GetOrderPromising(f.scope, reportsservice.OrderPromisingRequest{})
		f.must(step, err)
		if len(got.Products) != 1 || got.Products[0].ProductID != crate {
			t.Fatalf("%s: products = %+v, want the crate alone", step, got.Products)
		}
		return got.Summary, got.Products[0]
	}

	first := f.order(true, nil, orderLine(crate, 6, 10), orderLine(visit, 1, 50))
	f.wantStock("confirmed", crate, 10, 6)
	summary, p := position("one order")
	if summary.OrdersAtRisk != 0 || summary.UnitsShort != 0 || p.Available != 10 || p.Committed != 6 || p.Short != 0 || p.PromisableNow != 4 {
		t.Fatalf("a covered order = %+v %+v", summary, p)
	}

	// Four sit in a till cart: they are taken off once.
	_, err := f.inventory.ReserveStock(f.scope, inventorytypes.ReserveStockRequest{
		ProductID: crate, WarehouseID: f.warehouse, Quantity: 4, ReservationID: "cart-1",
	})
	f.must("cart", err)
	if summary, p = position("with a cart"); summary.UnitsShort != 0 || p.Available != 6 || p.PromisableNow != 0 {
		t.Fatalf("with a cart = %+v %+v", summary, p)
	}

	f.run("invoice two", "invoiceSalesOrder", map[string]any{"sales_order_id": first, "lines": []map[string]any{{"line": 0, "quantity": 2}}})
	f.wantStock("two shipped", crate, 8, 8)
	if summary, p = position("part invoiced"); summary.OpenOrders != 1 || summary.UnitsShort != 0 || p.Available != 4 || p.Committed != 4 || p.PromisableNow != 0 {
		t.Fatalf("a part-invoiced order = %+v %+v", summary, p)
	}
}
