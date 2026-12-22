//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	assetsservice "github.com/LinearBits/linear-erp/internal/modules/assets/service"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	taxmodule "github.com/LinearBits/linear-erp/internal/modules/tax"
	taxrepo "github.com/LinearBits/linear-erp/internal/modules/tax/repository"
	taxservice "github.com/LinearBits/linear-erp/internal/modules/tax/service"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// payablesFixture is a company with the standard chart, 14% tax on top of
// prices, and finance, reports and asset functions served over HTTP.
type payablesFixture struct {
	t                   *testing.T
	db                  *pgxpool.Pool
	ctx                 context.Context
	tenantID, companyID string
	crud                plugincaps.CRUDPort
	fin                 financeservice.Service
	reports             reportsservice.ReportService
	deps                pluginkit.ServiceDeps
	functions           http.Handler
}

func newPayablesFixture(t *testing.T) *payablesFixture {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	db := testutil.OpenIntegrationPool(t, ctx)
	f := &payablesFixture{t: t, db: db, tenantID: uuid.NewString(), companyID: uuid.NewString()}
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, f.tenantID, f.companyID, "Payables Tenant", "Payables Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{
			"tax_entries", "tax_rules", "tax_zones", "invoice_allocations", "transaction_ledgers", "journals", "payments", "expenses",
			"fixed_assets", "invoices", "vendors", "products", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs",
		} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE tenant_id = $1`, f.tenantID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, f.tenantID)
	})
	zoneID := "flow-tax-zone-" + f.companyID
	if _, err := db.Exec(ctx, `INSERT INTO tax_rules (id, tenant_id, company_id, tax_zone_id, name, rate, priority, is_compound)
		VALUES ($1, $2, $3, $4, 'VAT', 14, 1, false)`, uuid.NewString(), f.tenantID, f.companyID, zoneID); err != nil {
		t.Fatal(err)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	f.crud = crud.NewCRUDPort(entityRepo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(f.crud))
	reg.Register(plugincaps.CapTaxCalculation, taxmodule.NewTaxCalculationPort(
		taxservice.NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: f.crud, Registry: reg}), taxrepo.NewPostgresRepository(db, nil)), f.crud))
	f.deps = depstest.Complete(pluginkit.ServiceDeps{CRUD: f.crud, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	registerIntegrationCorePorts(f.deps)
	financeRepo := finrepo.NewRepository(db)
	f.fin = financeservice.NewService(f.deps, financeRepo)
	reg.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(f.fin, f.crud))
	reg.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(f.fin, financeRepo, f.crud, nil))
	f.reports = reportsservice.NewService(f.deps)

	fnRegistry := functions.NewRegistry()
	financeservice.RegisterFunctions(fnRegistry, f.fin)
	assetsservice.RegisterFunctions(fnRegistry, assetsservice.New(f.deps))
	fh, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{
		Repo: entityRepo, Registry: fnRegistry, Authz: permissiveIntegrationAuthPort{},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.functions = testutil.NewIntegrationScopeMiddleware(f.tenantID, f.companyID, "it-clerk", "tenant_admin")(fh.Routes())
	f.ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-clerk", Role: "tenant_admin"})
	_, err = f.fin.SeedChartOfAccounts(f.ctx, financetypes.SeedChartOfAccountsRequest{})
	f.must("seed chart", err)
	return f
}

func (f *payablesFixture) must(step string, err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("%s: %v", step, err)
	}
}

// call runs a function over HTTP and returns the status and the response data.
func (f *payablesFixture) call(name string, body map[string]any) (int, map[string]any, string) {
	f.t.Helper()
	rec := postAssetFunction(f.t, f.functions, name, body)
	var decoded map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &decoded)
	if data, ok := decoded["data"].(map[string]any); ok {
		decoded = data
	}
	return rec.Code, decoded, rec.Body.String()
}

func (f *payablesFixture) create(entity string, row map[string]any) string {
	f.t.Helper()
	id := uuid.NewString()
	row["id"], row["tenant_id"], row["company_id"] = id, f.tenantID, f.companyID
	_, err := f.crud.Create(f.ctx, entity, row)
	f.must("create "+entity, err)
	return id
}

func (f *payablesFixture) supplier(name, treatment string) string {
	f.t.Helper()
	return f.create("Vendor", map[string]any{"name": name, "tax_treatment": treatment})
}

func (f *payablesFixture) account(code string) string {
	f.t.Helper()
	var id string
	f.must("account "+code, f.db.QueryRow(f.ctx, `SELECT id FROM chart_of_accounts WHERE company_id = $1 AND account_code = $2`, f.companyID, code).Scan(&id))
	return id
}

// balance is the account's debit less its credit, over all posted lines.
func (f *payablesFixture) balance(code string) float64 {
	f.t.Helper()
	var v float64
	f.must("balance "+code, f.db.QueryRow(f.ctx, `SELECT COALESCE(SUM(debit - credit), 0)::float8 FROM transaction_ledgers WHERE company_id = $1 AND account_id = $2`,
		f.companyID, f.account(code)).Scan(&v))
	return v
}

func (f *payablesFixture) wantBalances(step string, want map[string]float64) {
	f.t.Helper()
	for code, v := range want {
		if got := f.balance(code); math.Abs(got-v) > 0.005 {
			f.t.Errorf("%s: account %s = %v, want %v", step, code, got, v)
		}
	}
	rec, err := f.fin.GetSubledgerReconciliation(f.ctx, financetypes.SubledgerReconciliationRequest{})
	f.must("reconcile", err)
	if !rec.Balanced {
		f.t.Errorf("%s: payables do not agree with their control account: %+v", step, rec)
	}
}

func (f *payablesFixture) bill(supplierID, status string, items ...map[string]any) (map[string]any, error) {
	lines := make([]any, len(items))
	for i, item := range items {
		lines[i] = item
	}
	return f.fin.Invoices().Create(f.ctx, map[string]any{
		"invoice_type": "purchase", "status": status, "supplier_id": supplierID, "invoice_date": "2026-11-20", "items": lines,
	})
}

func billLines(t *testing.T, bill map[string]any) []map[string]any {
	t.Helper()
	var lines []map[string]any
	if err := conv.ToStruct(conv.ExtractItems(bill["items"]), &lines); err != nil {
		t.Fatal(err)
	}
	return lines
}

func (f *payablesFixture) asset(billID string) map[string]any {
	f.t.Helper()
	rows, _, err := f.crud.List(f.ctx, "FixedAsset", map[string]any{"tenant_id": f.tenantID, "company_id": f.companyID}, 10, 0)
	f.must("list assets", err)
	for _, row := range rows {
		full, err := f.crud.Get(f.ctx, "FixedAsset", crud.Stringify(row["id"]))
		f.must("get asset", err)
		if billID == "" || crud.Stringify(full["source_invoice_id"]) == billID {
			return full
		}
	}
	return nil
}

// A bill's lines are booked where each one says: a category, an account, or a
// fixed asset, which the bill puts on the register. Cancelling the bill takes
// all of it back.
func TestSupplierBillCoding(t *testing.T) {
	f := newPayablesFixture(t)
	supplier := f.supplier("Landlord and Sons", "standard")
	draft, err := f.bill(supplier, "draft",
		map[string]any{"description": "November rent", "quantity": 1, "unit_price": 1000, "expense_category": "Rent"},
		map[string]any{"description": "Shop insurance", "quantity": 1, "unit_price": 300, "account_id": f.account("6500")},
		map[string]any{"description": "Laptop", "quantity": 1, "unit_price": 2000, "fixed_asset": true, "asset_category": "computers"},
		map[string]any{"description": "Keys cut", "quantity": 1, "unit_price": 50},
		map[string]any{"description": "Books, no tax charged", "quantity": 1, "unit_price": 100, "tax_rate": 0},
	)
	f.must("save the bill", err)
	items := billLines(t, draft)
	if crud.Stringify(items[0]["account_name"]) != "6100 Rent Expense" || crud.Stringify(items[1]["account_name"]) != "6500 Insurance" {
		t.Fatalf("the lines name their accounts: %v / %v", items[0]["account_name"], items[1]["account_name"])
	}
	if tax := conv.ToFloat64(draft["tax"]); math.Abs(tax-469) > 0.005 {
		t.Fatalf("tax = %v, want 14%% of all but the untaxed line", tax)
	}
	if f.asset("") != nil {
		t.Fatal("a draft bill bought nothing yet")
	}
	billID := crud.Stringify(draft["id"])
	_, err = f.fin.Invoices().Update(f.ctx, billID, map[string]any{"status": "sent"})
	f.must("issue the bill", err)
	f.wantBalances("issued", map[string]float64{"6100": 1000, "6500": 300, "1500": 2000, "6900": 150, "1250": 469, "2000": -3919})

	asset := f.asset(billID)
	if asset == nil || asset["status"] != "active" || asset["name"] != "Laptop" || asset["category"] != "computers" ||
		conv.ToFloat64(asset["purchase_cost"]) != 2000 || conv.ToFloat64(asset["current_value"]) != 2000 || conv.ToFloat64(asset["source_invoice_line"]) != 2 {
		t.Fatalf("asset = %v", asset)
	}

	// Posting it again changes nothing.
	_, err = f.fin.ProcessInvoiceAccounting(f.ctx, financetypes.ProcessInvoiceAccountingRequest{InvoiceID: billID})
	f.must("post again", err)
	var assets int
	f.must("count assets", f.db.QueryRow(f.ctx, `SELECT count(*) FROM fixed_assets WHERE tenant_id = $1`, f.tenantID).Scan(&assets))
	if assets != 1 {
		t.Fatalf("%d assets after posting twice", assets)
	}

	// Once the asset depreciates, the bill it is based on is fixed.
	assetID := crud.Stringify(asset["id"])
	_, err = f.db.Exec(f.ctx, `UPDATE fixed_assets SET current_value = 1900 WHERE id = $1`, assetID)
	f.must("depreciate", err)
	if _, err := f.fin.Invoices().Update(f.ctx, billID, map[string]any{"status": "cancelled"}); err == nil || !strings.Contains(err.Error(), "depreciation posted") {
		t.Fatalf("cancelled under a depreciated asset: %v", err)
	}
	_, err = f.db.Exec(f.ctx, `UPDATE fixed_assets SET current_value = 2000 WHERE id = $1`, assetID)
	f.must("restore", err)
	_, err = f.fin.Invoices().Update(f.ctx, billID, map[string]any{"status": "cancelled"})
	f.must("cancel the bill", err)
	f.wantBalances("cancelled", map[string]float64{"6100": 0, "6500": 0, "1500": 0, "6900": 0, "1250": 0, "2000": 0})
	if asset = f.asset(""); asset["status"] != "draft" || crud.Stringify(asset["source_invoice_id"]) != "" {
		t.Fatalf("the cancelled bill's asset = %v", asset)
	}

	// The bill that replaces it buys the same asset, once.
	again, err := f.bill(supplier, "sent", map[string]any{"description": "Laptop, corrected", "quantity": 1, "unit_price": 1800, "fixed_asset": true, "asset_id": assetID})
	f.must("issue the replacement", err)
	if asset = f.asset(crud.Stringify(again["id"])); asset == nil || crud.Stringify(asset["id"]) != assetID || conv.ToFloat64(asset["purchase_cost"]) != 1800 {
		t.Fatalf("replacement asset = %v", asset)
	}
	if _, err := f.bill(supplier, "sent", map[string]any{"description": "Laptop twice", "quantity": 1, "unit_price": 1800, "fixed_asset": true, "asset_id": assetID}); err == nil {
		t.Fatal("two bills bought the same asset")
	}
}

func TestSupplierBillCodingRefusals(t *testing.T) {
	f := newPayablesFixture(t)
	supplier := f.supplier("Any Supplier", "standard")
	stocked := f.create("Product", map[string]any{"name": "Shirt", "sku": "SH-1", "price": 10, "track_inventory": true})
	otherCompany := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(f.ctx, t, f.db, f.tenantID, otherCompany, "Payables Tenant", "Other Co")
	otherCtx := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: otherCompany, UserID: "it-clerk", Role: "tenant_admin"})
	_, err := f.fin.SeedChartOfAccounts(otherCtx, financetypes.SeedChartOfAccountsRequest{})
	f.must("seed the other chart", err)
	var foreignAccount string
	f.must("other account", f.db.QueryRow(f.ctx, `SELECT id FROM chart_of_accounts WHERE company_id = $1 AND account_code = '6100'`, otherCompany).Scan(&foreignAccount))

	for name, c := range map[string]struct {
		line map[string]any
		want string
	}{
		"a control account":           {map[string]any{"description": "x", "account_id": f.account("2000")}, "kept by its documents"},
		"the fixed assets account":    {map[string]any{"description": "x", "account_id": f.account("1500")}, "mark the line as a fixed asset"},
		"a cash account":              {map[string]any{"description": "x", "account_id": f.account("1020")}, "holds cash"},
		"revenue":                     {map[string]any{"description": "x", "account_id": f.account("4000")}, "expense, asset or liability"},
		"another company's account":   {map[string]any{"description": "x", "account_id": foreignAccount}, "does not exist"},
		"a stocked product":           {map[string]any{"product_id": stocked, "account_id": f.account("6500")}, "kept in stock"},
		"a landed cost":               {map[string]any{"description": "x", "landed_cost": true, "account_id": f.account("6500")}, "landed cost"},
		"an asset with an account":    {map[string]any{"description": "x", "fixed_asset": true, "account_id": f.account("6500")}, "fixed assets account"},
		"a rate over 100":             {map[string]any{"description": "x", "tax_rate": 140}, "between 0 and 100"},
		"an asset that costs nothing": {map[string]any{"description": "x", "fixed_asset": true, "unit_price": 0}, "needs a cost"},
	} {
		if _, ok := c.line["unit_price"]; !ok {
			c.line["unit_price"] = 10
		}
		c.line["quantity"] = 1
		if _, err := f.bill(supplier, "draft", c.line); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// Prepaid insurance is an asset no document keeps.
	if _, err := f.bill(supplier, "sent", map[string]any{"description": "Insurance 2027", "quantity": 1, "unit_price": 100, "account_id": f.account("1300")}); err != nil {
		t.Errorf("prepaid expense: %v", err)
	}
}

// A supplier that is not registered for tax charges none: the bill totals what
// its paper says and claims nothing.
func TestSupplierBillWithoutTax(t *testing.T) {
	f := newPayablesFixture(t)
	registered, unregistered := f.supplier("Registered", "standard"), f.supplier("Corner shop", "not_registered")
	bill, err := f.bill(registered, "draft", map[string]any{"description": "Cleaning", "quantity": 1, "unit_price": 200})
	f.must("bill", err)
	if conv.ToFloat64(bill["total"]) != 228 {
		t.Fatalf("a registered supplier's total = %v", bill["total"])
	}
	bill, err = f.fin.Invoices().Update(f.ctx, crud.Stringify(bill["id"]), map[string]any{"supplier_id": unregistered})
	f.must("change the supplier", err)
	if conv.ToFloat64(bill["total"]) != 200 || conv.ToFloat64(bill["tax"]) != 0 {
		t.Fatalf("an unregistered supplier's total = %v, tax %v", bill["total"], bill["tax"])
	}
	_, err = f.fin.Invoices().Update(f.ctx, crud.Stringify(bill["id"]), map[string]any{"status": "sent"})
	f.must("issue", err)
	f.wantBalances("issued", map[string]float64{"6900": 200, "1250": 0, "2000": -200})
}

// The tax on an expense receipt is claimed: it is input tax and the rest is
// the cost, however the expense was recorded, and cancelling takes both back.
func TestExpenseTax(t *testing.T) {
	f := newPayablesFixture(t)
	supplier := f.supplier("Office Mart", "standard")
	body := map[string]any{
		"amount": 114, "tax_amount": 14, "category": "Supplies", "description": "Printer paper", "expense_date": "2026-11-21",
		"payment_method": "cash", "supplier_id": supplier, "idempotency_key": "exp-1",
	}
	code, out, raw := f.call("recordPaidExpense", body)
	if code != http.StatusOK {
		t.Fatalf("recordPaidExpense: %d %s", code, raw)
	}
	expense, _ := out["expense"].(map[string]any)
	if expense["supplier_name"] != "Office Mart" || conv.ToFloat64(expense["tax_amount"]) != 14 {
		t.Fatalf("expense = %v", expense)
	}
	f.wantBalances("recorded", map[string]float64{"6400": 100, "1250": 14, "1000": -114})
	if code, out, raw = f.call("recordPaidExpense", body); code != http.StatusOK || out["already_recorded"] != true {
		t.Fatalf("a retry: %d %s", code, raw)
	}
	body["tax_amount"] = 10
	if code, _, raw = f.call("recordPaidExpense", body); code != http.StatusConflict {
		t.Fatalf("the same key with other tax: %d %s", code, raw)
	}
	f.wantBalances("retried", map[string]float64{"6400": 100, "1250": 14})

	summary, err := f.reports.GetTaxSummary(f.ctx, reportstypes.ReportRequest{TenantID: f.tenantID, CompanyID: f.companyID, DateFrom: "2026-11-01", DateTo: "2026-11-30"})
	f.must("tax summary", err)
	if math.Abs(summary.InputTaxPaid-14) > 0.005 {
		t.Fatalf("input tax claimed = %+v", summary)
	}

	unregistered := f.supplier("Street vendor", "not_registered")
	for want, bad := range map[string]map[string]any{
		"charges no tax":       {"supplier_id": unregistered, "tax_amount": 1},
		"less than the amount": {"tax_amount": 20},
		"minor units":          {"tax_amount": 1.234},
		"not found":            {"supplier_id": uuid.NewString()},
	} {
		req := map[string]any{"amount": 20, "description": "Bad", "idempotency_key": uuid.NewString()}
		for k, v := range bad {
			req[k] = v
		}
		if code, _, raw = f.call("recordPaidExpense", req); code < 400 || code >= 500 || !strings.Contains(raw, want) {
			t.Errorf("%v: %d %s, want %q", bad, code, raw, want)
		}
	}

	// A claim by an employee names its supplier when it is filed, and owes the
	// employee the whole amount once approved.
	claim := func(status string) string {
		return f.create("Expense", map[string]any{
			"amount": 57, "tax_amount": 7, "category": "Utilities", "description": "Water", "expense_date": "2026-11-22", "status": status,
			"supplier_id": supplier, "created_by_id": "it-employee", "paid_by": "it-employee",
		})
	}
	filed, approved := claim("draft"), claim("pending")
	if code, _, raw = f.call("submitExpenseForApproval", map[string]any{"expense_id": filed}); code != http.StatusOK {
		t.Fatalf("submit: %d %s", code, raw)
	}
	stored, err := f.crud.Get(f.ctx, "Expense", filed)
	f.must("reload the claim", err)
	if stored["supplier_name"] != "Office Mart" {
		t.Fatalf("the claim's supplier = %v", stored["supplier_name"])
	}
	if code, _, raw = f.call("approveExpense", map[string]any{"expense_id": approved}); code != http.StatusOK {
		t.Fatalf("approve: %d %s", code, raw)
	}
	f.wantBalances("approved", map[string]float64{"6200": 50, "1250": 21, "2170": -57})
	if code, _, raw = f.call("cancelExpense", map[string]any{"expense_id": approved}); code != http.StatusOK {
		t.Fatalf("cancel: %d %s", code, raw)
	}
	f.wantBalances("cancelled", map[string]float64{"6200": 0, "1250": 14, "2170": 0})
}
