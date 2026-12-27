//go:build integration

package repository_test

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The sales figures run against the real schema: a return counts on the day
// it was made, a voided sale not at all, and product revenue net of what came
// back. The window's documents are the sales and returns those figures count.
func TestReportingPortWindowFigures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Sales Reporting Tenant", "Sales Reporting Company")
	t.Cleanup(func() {
		for _, table := range []string{"returns", "sale_items", "sales", "registers", "products"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	saleA, saleVoid, saleC, returnA, returnVoid := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	p1, p2 := uuid.NewString(), uuid.NewString()
	mustExec(`INSERT INTO products (id, tenant_id, company_id, name, sku) VALUES ($1, $3, $4, 'Widget', 'W-1'), ($2, $3, $4, 'Gadget', 'G-1')`,
		p1, p2, tenantID, companyID)
	// A sale belongs to a register.
	register := uuid.NewString()
	mustExec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Till')`, register, tenantID, companyID)
	// No employee record: the cashier is the user who rang the sale up.
	// sales_void_state_chk: a voided sale carries the flag and the time too.
	sale := `INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total, sale_date, created_by, cashier_name, voided, voided_at)
		VALUES ($1, $2, $3, '` + register + `', 'USD', $4, $5, $6, $7, $8, $4 = 'voided', CASE WHEN $4 = 'voided' THEN $6::timestamptz END)`
	mustExec(sale, saleA, tenantID, companyID, "completed", 115, at("2026-09-10T10:00:00Z"), "u1", "Amal")
	mustExec(sale, saleVoid, tenantID, companyID, "voided", 50, at("2026-09-10T11:00:00Z"), "u1", "Amal")
	// 23:30 UTC is already the next day in Cairo.
	mustExec(sale, saleC, tenantID, companyID, "completed", 20, at("2026-09-11T23:30:00Z"), "u2", "Badr")
	item := `INSERT INTO sale_items (sale_id, tenant_id, company_id, product_id, item_name, quantity, line_total) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	mustExec(item, saleA, tenantID, companyID, p1, "Widget", 2, 100)
	mustExec(item, saleVoid, tenantID, companyID, p1, "Widget", 1, 50)
	mustExec(item, saleC, tenantID, companyID, p2, "Gadget", 1, 20)
	// A return states what it refunds: amounts that add up, and lines its
	// sale sold.
	mustExec(`UPDATE sales SET items = jsonb_build_array(jsonb_build_object('product_id', $2::text, 'quantity', 2)) WHERE id = $1`, saleA, p1)
	mustExec(`INSERT INTO returns (id, tenant_id, company_id, sale_id, status, subtotal, tax, restocking_fee, total, return_date, returned_at, created_by, cashier_name, items, return_number)
		VALUES ($1, $2, $3, $4, 'completed', 50, 7.5, 0, 57.5, $5, $5, 'u2', 'Badr', $6::jsonb, 'RET-1')`,
		returnA, tenantID, companyID, saleA, at("2026-09-12T12:00:00Z"),
		`[{"product_id":"`+p1+`","product_name":"Widget","quantity_returned":1,"subtotal":50,"net_refund":57.5}]`)
	// A voided return refunds nothing: it does not come off revenue.
	mustExec(`INSERT INTO returns (id, tenant_id, company_id, sale_id, status, subtotal, tax, restocking_fee, total, return_date, returned_at, created_by, cashier_name, items, voided, voided_at)
		VALUES ($1, $2, $3, $4, 'completed', 10, 0, 0, 10, $5, $5, 'u2', 'Badr', $6::jsonb, true, $5)`,
		returnVoid, tenantID, companyID, saleA, at("2026-09-12T13:00:00Z"),
		`[{"product_id":"`+p1+`","product_name":"Widget","quantity_returned":1,"subtotal":10}]`)

	port := repository.NewReportingPort(pool)
	w := plugincaps.SalesWindow{
		TenantID: tenantID, CompanyID: companyID,
		Start: at("2026-09-01T00:00:00Z"), End: at("2026-09-30T00:00:00Z"), TZ: "Africa/Cairo",
	}
	mustExec(sale, uuid.NewString(), tenantID, companyID, "completed", 50, w.End, "u1", "Amal")
	mustExec(`INSERT INTO returns (id, tenant_id, company_id, sale_id, status, subtotal, tax, restocking_fee, total, return_date, returned_at, created_by, cashier_name, items)
		VALUES ($1, $2, $3, $4, 'completed', 7.5, 0, 0, 7.5, $5, $5, 'u2', 'Badr', jsonb_build_array(jsonb_build_object('product_id', $6::text, 'quantity_returned', 1)))`,
		uuid.NewString(), tenantID, companyID, saleA, w.End, p1)

	daily, err := port.DailyRevenue(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	wantDaily := []plugincaps.SalesDayRevenue{
		{Date: "2026-09-10", Sales: 115, Net: 115, Transactions: 1},
		{Date: "2026-09-12", Sales: 20, Returns: 57.5, Net: -37.5, Transactions: 1, ReturnCount: 1},
	}
	if !reflect.DeepEqual(daily, wantDaily) {
		t.Fatalf("daily = %+v, want %+v", daily, wantDaily)
	}
	nextWindow := w
	nextWindow.Start = w.End
	nextWindow.End = at("2026-10-01T00:00:00Z")
	nextDaily, err := port.DailyRevenue(ctx, nextWindow)
	if err != nil {
		t.Fatal(err)
	}
	if len(nextDaily) != 1 || nextDaily[0] != (plugincaps.SalesDayRevenue{Date: "2026-09-30", Sales: 50, Returns: 7.5, Net: 42.5, Transactions: 1, ReturnCount: 1}) {
		t.Fatalf("next daily = %+v", nextDaily)
	}

	saleIDs, returnIDs, err := port.WindowDocumentIDs(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(saleIDs)
	wantSales := []string{saleA, saleC}
	sort.Strings(wantSales)
	if !reflect.DeepEqual(saleIDs, wantSales) || !reflect.DeepEqual(returnIDs, []string{returnA}) {
		t.Fatalf("window documents = %v / %v, want sales %v and return %s (no void)", saleIDs, returnIDs, wantSales, returnA)
	}

	products, err := port.RevenueByProduct(ctx, w, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 || products[0].ProductID != p1 || products[0].Quantity != 1 || products[0].Revenue != 50 ||
		products[0].SKU != "W-1" || products[1].ProductID != p2 || products[1].Revenue != 20 {
		t.Fatalf("products = %+v", products)
	}
	if top, err := port.RevenueByProduct(ctx, w, 1); err != nil || len(top) != 1 || top[0].ProductID != p1 {
		t.Fatalf("top product = %+v, %v", top, err)
	}

	cashiers, err := port.RevenueByCashier(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	if len(cashiers) != 2 || cashiers[0].CashierID != "u1" || cashiers[0].Sales != 115 ||
		cashiers[1].CashierName != "Badr" || cashiers[1].Returns != 57.5 {
		t.Fatalf("cashiers = %+v", cashiers)
	}

	if categories, err := port.RevenueByCategory(ctx, w); err != nil || len(categories) != 1 || categories[0].Revenue != 70 {
		t.Fatalf("categories = %+v, %v; want one uncategorised row of 70", categories, err)
	}

	totals, err := port.WindowTotals(ctx, w)
	if err != nil || totals != (plugincaps.SalesWindowTotals{Count: 2, Total: 135, ReturnCount: 1, Returns: 57.5, Net: 77.5}) {
		t.Fatalf("totals = %+v, %v", totals, err)
	}

	// "Own records": u1's sale and the return of it, not u2's sale.
	w.Scope = plugincaps.RowScope{"created_by": "u1"}
	own, err := port.DailyRevenue(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	if len(own) != 2 || own[0].Sales != 115 || own[1].Sales != 0 || own[1].Returns != 57.5 {
		t.Fatalf("own daily = %+v", own)
	}
	if _, err := port.DailyRevenue(ctx, plugincaps.SalesWindow{TenantID: tenantID, CompanyID: companyID, Scope: plugincaps.RowScope{"1bad": "x"}}); err == nil {
		t.Fatal("a scope SQL cannot express was accepted")
	}

	numbers, err := port.ReturnNumbers(ctx, tenantID, []string{returnA, returnVoid, uuid.NewString()})
	if err != nil || !reflect.DeepEqual(numbers, map[string]string{returnA: "RET-1", returnVoid: ""}) {
		t.Fatalf("return numbers = %v, %v", numbers, err)
	}
	if numbers, err := port.ReturnNumbers(ctx, uuid.NewString(), []string{returnA}); err != nil || len(numbers) != 0 {
		t.Fatalf("another tenant's return numbers = %v, %v", numbers, err)
	}
}

// The recent sales of the shop landing page: not drafts or held sales, a sale
// without a sale date by its creation time, newest first, the company's only.
func TestReportingPortRecentSalesAndTotals(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompany := uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Shop Tenant", "Shop A")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, otherCompany, "Shop Tenant", "Shop B")
	t.Cleanup(func() {
		for _, table := range []string{"returns", "sales", "registers"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	now := time.Now().UTC()
	for _, company := range []string{companyID, otherCompany} {
		exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $1, 'Till')`, company, tenantID)
	}
	sale := `INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total, sale_date, sale_number, customer_name, voided, voided_at)
		VALUES ($1, $2, $3, $3, 'USD', $4, $5, $6, $7, $8, $4 = 'voided', CASE WHEN $4 = 'voided' THEN $6::timestamptz END)`
	saleB := uuid.NewString()
	exec(sale, uuid.NewString(), tenantID, companyID, "completed", 40, now.Add(-2*time.Minute), "S-1", "")
	exec(sale, saleB, tenantID, companyID, "partially_refunded", 60, now.Add(-time.Minute), "S-2", "Mona")
	exec(sale, uuid.NewString(), tenantID, companyID, "voided", 99, now.Add(-time.Minute), "S-3", "")
	exec(sale, uuid.NewString(), tenantID, companyID, "draft", 5, now.Add(-30*time.Second), "S-DRAFT", "")
	exec(sale, uuid.NewString(), tenantID, otherCompany, "completed", 500, now.Add(-time.Minute), "B-1", "")
	// A sale without a sale date counts on the day it was created (now).
	exec(sale, uuid.NewString(), tenantID, companyID, "completed", 25, nil, "S-4", "")
	exec(`UPDATE sales SET items = '[{"product_id": "p1", "quantity": 4}]' WHERE id = $1`, saleB)
	exec(`INSERT INTO returns (id, tenant_id, company_id, sale_id, status, subtotal, tax, restocking_fee, total, return_date, returned_at, items)
		VALUES ($1, $2, $3, $4, 'completed', 15, 0, 0, 15, $5, $5, '[{"product_id": "p1", "quantity_returned": 1}]')`,
		uuid.NewString(), tenantID, companyID, saleB, now)

	port := repository.NewReportingPort(pool)
	totals, err := port.WindowTotals(ctx, plugincaps.SalesWindow{
		TenantID: tenantID, CompanyID: companyID, Start: now.Add(-time.Hour), End: now.Add(time.Hour), TZ: "UTC",
	})
	if err != nil || totals != (plugincaps.SalesWindowTotals{Count: 3, Total: 125, ReturnCount: 1, Returns: 15, Net: 110}) {
		t.Fatalf("sales totals = %+v, %v", totals, err)
	}

	recent, err := port.RecentSales(ctx, tenantID, companyID, nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	var numbers []string
	for _, a := range recent {
		if a.Kind != "sale" {
			t.Fatalf("recent sale kind = %q", a.Kind)
		}
		numbers = append(numbers, a.Number)
	}
	want := []string{"S-4", "S-2", "S-3", "S-1"}
	if len(numbers) != len(want) || numbers[0] != "S-4" || numbers[3] != "S-1" {
		// S-2 and S-3 share a timestamp; either order is fine.
		t.Fatalf("recent = %v, want %v", numbers, want)
	}
	if limited, err := port.RecentSales(ctx, tenantID, companyID, nil, 2); err != nil || len(limited) != 2 || limited[0].Number != "S-4" {
		t.Fatalf("limit 2 = %+v, %v", limited, err)
	}
	if none, err := port.RecentSales(ctx, tenantID, companyID, plugincaps.RowScope{"id": "no-rows"}, 10); err != nil || len(none) != 0 {
		t.Fatalf("scoped to no rows = %+v, %v", none, err)
	}
}

// Purchases per customer, for scoring the customer base: the sales that count
// toward revenue, their refunds off, on the company's calendar; a sale with
// no customer, a voided one and one outside the window count for nobody.
func TestReportingPortPurchasesByCustomer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Customer Purchases Tenant", "Customer Purchases Company")
	t.Cleanup(func() {
		for _, table := range []string{"returns", "sales", "registers", "customers", "products"} {
			_, _ = pool.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
	})
	mustExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, sql)
		}
	}
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	regular, once := uuid.NewString(), uuid.NewString()
	mustExec(`INSERT INTO customers (id, tenant_id, company_id, full_name) VALUES ($1, $3, $4, 'Regular'), ($2, $3, $4, 'Once')`,
		regular, once, tenantID, companyID)
	register := uuid.NewString()
	mustExec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Till')`, register, tenantID, companyID)
	sale := func(customer any, status string, total float64, when, by string) string {
		t.Helper()
		id := uuid.NewString()
		mustExec(`INSERT INTO sales (id, tenant_id, company_id, register_id, customer_id, currency, status, total, sale_date, created_by, voided, voided_at)
			VALUES ($1, $2, $3, $4, $5, 'USD', $6, $7, $8, $9, $6 = 'voided', CASE WHEN $6 = 'voided' THEN $8::timestamptz END)`,
			id, tenantID, companyID, register, customer, status, total, at(when), by)
		return id
	}
	first := sale(regular, "completed", 100, "2026-09-03T10:00:00Z", "u1")
	// 23:30 UTC on the 20th is already the 21st in Cairo.
	sale(regular, "partially_refunded", 60, "2026-09-20T23:30:00Z", "u2")
	sale(regular, "voided", 500, "2026-09-05T10:00:00Z", "u1")    // voided: not a purchase
	sale(regular, "completed", 900, "2026-08-15T10:00:00Z", "u1") // before the window
	sale(once, "completed", 40, "2026-09-10T09:00:00Z", "u1")
	sale(nil, "completed", 75, "2026-09-11T09:00:00Z", "u1") // a walk-in: nobody's
	// 25 comes back on the regular's first sale. A return states lines its
	// sale sold, and amounts that add up.
	product := uuid.NewString()
	mustExec(`INSERT INTO products (id, tenant_id, company_id, name, sku) VALUES ($1, $2, $3, 'Widget', $4)`,
		product, tenantID, companyID, "CP-"+product[:8])
	mustExec(`UPDATE sales SET items = jsonb_build_array(jsonb_build_object('product_id', $2::text, 'quantity', 4)) WHERE id = $1`, first, product)
	mustExec(`INSERT INTO returns (id, tenant_id, company_id, sale_id, customer_id, status, subtotal, tax, restocking_fee, total, return_date, returned_at, created_by, items)
		VALUES ($1, $2, $3, $4, $7, 'completed', 25, 0, 0, 25, $5, $5, 'u1', $6::jsonb)`,
		uuid.NewString(), tenantID, companyID, first, at("2026-09-08T12:00:00Z"),
		`[{"product_id":"`+product+`","product_name":"Widget","quantity_returned":1,"subtotal":25,"net_refund":25}]`, regular)

	port := repository.NewReportingPort(pool)
	w := plugincaps.SalesWindow{
		TenantID: tenantID, CompanyID: companyID,
		Start: at("2026-09-01T00:00:00Z"), End: at("2026-10-01T00:00:00Z"), TZ: "Africa/Cairo",
	}
	day := func(s string) time.Time {
		v, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	got, err := port.PurchasesByCustomer(ctx, w, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := []plugincaps.CustomerPurchases{
		{CustomerID: regular, Orders: 2, Spent: 135, First: day("2026-09-03"), Last: day("2026-09-21")},
		{CustomerID: once, Orders: 1, Spent: 40, First: day("2026-09-10"), Last: day("2026-09-10")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("purchases = %+v, want %+v", got, want)
	}

	// The biggest spender first, cut to the limit; no limit, no rows.
	if top, err := port.PurchasesByCustomer(ctx, w, 1); err != nil || len(top) != 1 || top[0].CustomerID != regular {
		t.Fatalf("top customer = %+v, %v", top, err)
	}
	if none, err := port.PurchasesByCustomer(ctx, w, 0); err != nil || none == nil || len(none) != 0 {
		t.Fatalf("limit 0 = %+v, %v", none, err)
	}

	// "Own records": only the sales u2 rang up, and the returns of those.
	w.Scope = plugincaps.RowScope{"created_by": "u2"}
	own, err := port.PurchasesByCustomer(ctx, w, 100)
	if err != nil || len(own) != 1 || own[0].CustomerID != regular || own[0].Orders != 1 || own[0].Spent != 60 {
		t.Fatalf("own purchases = %+v, %v", own, err)
	}

	// Another company sees none of it.
	other := plugincaps.SalesWindow{TenantID: tenantID, CompanyID: uuid.NewString(), Start: w.Start, End: w.End}
	if rows, err := port.PurchasesByCustomer(ctx, other, 100); err != nil || len(rows) != 0 {
		t.Fatalf("another company's purchases = %+v, %v", rows, err)
	}
}

// A busy shop's year holds more documents than any page: finance sums the
// tenders of the listed ones, so a missing id is money missing by method.
func TestWindowDocumentIDsListsEveryDocument(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, "Busy Tenant", "Busy Shop")
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Rolled back: the rows are only read inside the transaction.
	defer func() { _ = tx.Rollback(context.Background()) }()
	const sales = 50_001
	day := time.Date(2026, 9, 10, 12, 0, 0, 0, time.UTC)
	for _, seed := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1::text || '-till', $1::text::uuid, $2, 'Till')`, []any{tenantID, companyID}},
		{`INSERT INTO sales (id, tenant_id, company_id, register_id, currency, status, total, sale_date)
			SELECT $1::text || '-' || n, $1::text::uuid, $2, $1::text || '-till', 'USD', 'completed', 1, $3 FROM generate_series(1, $4::int) n`, []any{tenantID, companyID, day, sales}},
		{`INSERT INTO returns (id, tenant_id, company_id, sale_id, status, subtotal, tax, restocking_fee, total, return_date, returned_at, items)
			VALUES ($1::text || '-return', $1::text::uuid, $2, $1::text || '-1', 'completed', 1, 0, 0, 1, $3, $3, '[{"product_id":"p","quantity_returned":1}]')`, []any{tenantID, companyID, day}},
	} {
		if _, err := tx.Exec(ctx, seed.sql, seed.args...); err != nil {
			t.Fatalf("seed: %v\n%s", err, seed.sql)
		}
	}
	saleIDs, returnIDs, err := repository.NewReportingPort(pool).WindowDocumentIDs(db.ContextWithTx(ctx, tx), plugincaps.SalesWindow{
		TenantID: tenantID, CompanyID: companyID, Start: day.AddDate(0, 0, -1), End: day.AddDate(0, 0, 1), TZ: "UTC",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saleIDs) != sales || len(returnIDs) != 1 {
		t.Fatalf("window documents = %d sales and %d returns, want %d and 1", len(saleIDs), len(returnIDs), sales)
	}
}
