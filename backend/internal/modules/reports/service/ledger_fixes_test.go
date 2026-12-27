package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// ledgerArgsStub records each ledger window aggregated and answers with rows
// (or, when set, with byWindow keyed "from..to").
type ledgerArgsStub struct {
	reportsFinanceLookupStub
	rows     []plugincaps.FinanceLedgerAggregateRow
	byWindow map[string][]plugincaps.FinanceLedgerAggregateRow
	windows  []string
}

type invoiceListErrorRepo struct {
	plugincaps.CRUDPort
	err error
}

func (r invoiceListErrorRepo) ListWithCursor(ctx context.Context, entity string, filters map[string]any, limit int32, cursor string) ([]map[string]any, int64, int64, error) {
	if entity == "Invoice" {
		return nil, 0, 0, r.err
	}
	return r.CRUDPort.ListWithCursor(ctx, entity, filters, limit, cursor)
}

func (l *ledgerArgsStub) AggregateLedgers(_ context.Context, _, _, from, to string) ([]plugincaps.FinanceLedgerAggregateRow, error) {
	window := from + ".." + to
	l.windows = append(l.windows, window)
	if rows, ok := l.byWindow[window]; ok {
		return rows, nil
	}
	return l.rows, nil
}

// AggregateLedgerSources answers the window's rows of accountIDs as POS sales.
func (l *ledgerArgsStub) AggregateLedgerSources(_ context.Context, _, _, from, to string, accountIDs []string) ([]plugincaps.FinanceLedgerSourceRow, error) {
	rows, ok := l.byWindow[from+".."+to]
	if !ok {
		rows = l.rows
	}
	var out []plugincaps.FinanceLedgerSourceRow
	for _, r := range rows {
		if slices.Contains(accountIDs, r.AccountID) {
			out = append(out, plugincaps.FinanceLedgerSourceRow{AccountID: r.AccountID, Source: "sale", Debit: r.Debit, Credit: r.Credit})
		}
	}
	return out, nil
}

func serviceWithLedger(repo *mockEntityRepo, stub *ledgerArgsStub) ReportService {
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapFinanceLookup, stub)
	reg.Register(plugincaps.CapAuthorization, authztest.RealAuthorizationPort())
	return NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: plugincaps.CRUDPort(repo), Registry: reg}))
}

func TestFinancialReportsRejectInvalidDateBeforeLedgerQuery(t *testing.T) {
	stub := &ledgerArgsStub{}
	svc := serviceWithLedger(newMockRepo(), stub)
	req := defaultParams()
	req.DateFrom = "2026-02-30"
	if _, err := svc.GetTrialBalance(testCtx(), req); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("trial balance invalid date error = %v", err)
	}
	req.DateFrom = ""
	req.DateTo = "tomorrow"
	if _, err := svc.GetBalanceSheet(testCtx(), req); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("balance sheet invalid date error = %v", err)
	}
	req.DateFrom = "2026-02-30"
	req.DateTo = ""
	if _, err := svc.GetBalanceSheet(testCtx(), req); apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("balance sheet invalid start date error = %v", err)
	}
	if len(stub.windows) != 0 {
		t.Fatalf("invalid date queried the full ledger: %v", stub.windows)
	}
}

func TestTaxSummaryFailsWhenInvoiceRowsAreUnavailable(t *testing.T) {
	readErr := errors.New("invoice list unavailable")
	svc := NewService(reportsTestDeps(invoiceListErrorRepo{CRUDPort: newMockRepo(), err: readErr}))
	resp, err := svc.GetTaxSummary(testCtx(), defaultParams())
	if resp != nil || !errors.Is(err, readErr) {
		t.Fatalf("tax summary returned partial invoice totals: response=%+v err=%v", resp, err)
	}
}

// Every sale raises an invoice, so a busy shop's filing period holds more of
// them than one report scans; the period of a return cannot be narrowed.
func TestTaxSummaryReadsEveryInvoiceReturnAndVoidOfTheWindow(t *testing.T) {
	priorLimit := reportMaxRows
	reportMaxRows = 10
	t.Cleanup(func() { reportMaxRows = priorLimit })
	repo := newMockRepo()
	count := int(pagination.ScanPageSize) + 5
	for i := range count {
		repo.seed("Invoice", map[string]any{"id": fmt.Sprintf("inv-%06d", i), "tenant_id": "tenant-test", "company_id": "company-test",
			"invoice_type": "sales", "status": "sent", "tax": 1.0, "subtotal": 10.0, "invoice_date": "2024-06-10T00:00:00Z"})
		repo.seed("Return", map[string]any{"id": fmt.Sprintf("ret-%06d", i), "tenant_id": "tenant-test", "company_id": "company-test",
			"status": "completed", "tax": 0.1, "subtotal": 1.0, "return_date": "2024-06-10T00:00:00Z"})
		// Voided in June, dated in May: each comes off June.
		repo.seed("Invoice", map[string]any{"id": fmt.Sprintf("old-%06d", i), "tenant_id": "tenant-test", "company_id": "company-test",
			"invoice_type": "sales", "status": "voided", "tax": 0.2, "subtotal": 2.0, "invoice_date": "2024-05-10T00:00:00Z"})
		repo.seed("JournalEntry", map[string]any{"id": fmt.Sprintf("jrn-%06d", i), "tenant_id": "tenant-test", "company_id": "company-test",
			"journal_type": "reversal", "reference_type": "invoice", "reference_id": fmt.Sprintf("old-%06d", i), "journal_date": "2024-06-12T00:00:00Z"})
	}
	req := defaultParams()
	req.DateFrom, req.DateTo = "2024-06-01", "2024-06-30"
	resp, err := NewService(reportsTestDeps(repo)).GetTaxSummary(testCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	if want := float64(count) * (10 - 1 - 2); resp.TaxableSales != want || resp.SalesInvoiceCount != count {
		t.Fatalf("taxable sales = %v over %d invoices, want %v over %d", resp.TaxableSales, resp.SalesInvoiceCount, want, count)
	}
}

func TestGetTaxSummary_AccountsNotDateScopedAndEmptyTypeIsSales(t *testing.T) {
	repo := newMockRepo()
	// The VAT account was opened long before the reporting period.
	repo.seed("Account", map[string]any{
		"id": "vat", "tenant_id": "tenant-test", "company_id": "company-test",
		"account_subtype": "tax_payable", "account_name": "VAT Payable", "created_at": "2020-01-01T00:00:00Z",
	})
	repo.seed("Invoice",
		map[string]any{"id": "inv-1", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "",
			"status": "sent", "tax": 14.0, "subtotal": 100.0, "invoice_date": "2024-06-10T00:00:00Z"},
		map[string]any{"id": "inv-draft", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales",
			"status": "draft", "tax": 50.0, "subtotal": 300.0, "invoice_date": "2024-06-11T00:00:00Z"},
		map[string]any{"id": "inv-late", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales",
			"status": "sent", "tax": 70.0, "subtotal": 500.0, "invoice_date": "2024-07-02T00:00:00Z"},
	)
	// Only the posting profile's tax account is output tax: another account
	// that merely has a tax subtype is not.
	stub := &ledgerArgsStub{rows: []plugincaps.FinanceLedgerAggregateRow{
		{AccountID: "vat", Credit: 14},
		{AccountID: "old-vat", AccountSubtype: "tax_payable", Credit: 9},
	}}
	stub.postingAccounts = map[string]string{"sales_tax_payable": "vat"}
	svc := serviceWithLedger(repo, stub)
	req := defaultParams()
	req.DateFrom = "2024-06-01"
	req.DateTo = "2024-06-30"
	tax, err := svc.GetTaxSummary(testCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	if tax.OutputTaxCollected != 14 {
		t.Errorf("output tax = %v, want 14 (account created before the period)", tax.OutputTaxCollected)
	}
	if tax.InvoiceTaxCollected != 14 || tax.SalesInvoiceCount != 1 || tax.TaxableSales != 100 {
		t.Errorf("invoice tax = %v count %d taxable %v, want 14/1/100", tax.InvoiceTaxCollected, tax.SalesInvoiceCount, tax.TaxableSales)
	}
}

func TestGetInventoryValuation_NegativeAndUnknownCost(t *testing.T) {
	repo := newMockRepo()
	repo.seed("StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-ok", "quantity_on_hand": 10.0})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-neg", "quantity_on_hand": -4.0})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-nocost", "quantity_on_hand": 3.0})),
	)
	repo.seed("Product",
		testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p-ok", "cost_price": 5.0})),
		testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p-neg", "cost_price": 5.0})),
	)
	svc := NewService(reportsTestDeps(repo))
	resp, err := svc.GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalValue != 30 {
		t.Fatalf("total = %v, want 30 (the -4 sold below zero valued at its cost, as the ledger holds it)", resp.TotalValue)
	}
	if resp.NegativeStockRows != 1 || resp.UnknownCostRows != 1 {
		t.Fatalf("flags = neg %d unknown %d, want 1/1", resp.NegativeStockRows, resp.UnknownCostRows)
	}
}

// Stock still held by a deleted product keeps its name and cost, flagged as deleted.
func TestGetInventoryValuation_NamesADeletedProduct(t *testing.T) {
	repo := newMockRepo()
	repo.seed("StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-gone", "product_name": "", "quantity_on_hand": 4.0})),
	)
	repo.seed("Product",
		testutil.NewProduct(testutil.WithFields(map[string]any{
			"id": "p-gone", "name": "Old tea", "cost_price": 2.5, "deleted_at": "2026-12-01T00:00:00Z",
		})),
	)
	resp, err := NewService(reportsTestDeps(repo)).GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(resp.Rows))
	}
	row := resp.Rows[0]
	if row.ProductName != "Old tea" || !row.ProductDeleted || row.TotalValue != 10 || row.CostUnknown {
		t.Fatalf("row = %+v, want Old tea, deleted, valued at 10", row)
	}
}

// Stock of an archived product's variants, or of a deleted variant, is valued
// at each variant's own cost, under its own name.
func TestGetInventoryValuation_ValuesVariantsOfAnArchivedProduct(t *testing.T) {
	repo := newMockRepo()
	repo.seed("StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"id": "sl-s", "product_id": "p-tea", "product_variant_id": "v-small", "product_name": "", "quantity_on_hand": 10.0})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"id": "sl-l", "product_id": "p-tea", "product_variant_id": "v-large", "product_name": "", "quantity_on_hand": 10.0})),
	)
	repo.seed("Product", testutil.NewProduct(testutil.WithFields(map[string]any{
		"id": "p-tea", "name": "Tea", "cost_price": 0.0, "archived": true,
	})))
	repo.seed("ProductVariant",
		map[string]any{"id": "v-small", "tenant_id": "tenant-test", "company_id": "company-test", "product_id": "p-tea", "name": "Tea small", "cost_price": 2.0},
		map[string]any{"id": "v-large", "tenant_id": "tenant-test", "company_id": "company-test", "product_id": "p-tea", "name": "Tea large", "cost_price": 5.0, "deleted_at": "2026-12-01T00:00:00Z"},
	)
	resp, err := NewService(reportsTestDeps(repo)).GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalValue != 70 {
		t.Fatalf("total = %v, want 70 (10 at 2 and 10 at 5); rows = %+v", resp.TotalValue, resp.Rows)
	}
	names := map[string]bool{}
	for _, row := range resp.Rows {
		names[row.ProductName] = true
	}
	if !names["Tea small"] || !names["Tea large"] {
		t.Fatalf("rows = %+v, want each variant by name", resp.Rows)
	}
}

// A warehouse sold below zero nets against the product's stock elsewhere, as
// the inventory valuation and the ledger do: 10 here and -3 there are 7 units.
func TestGetInventoryValuation_NegativeRowNetsAgainstOtherWarehouses(t *testing.T) {
	repo := newMockRepo()
	repo.seed("StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-two", "warehouse_id": "w1", "quantity_on_hand": 10.0})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-two", "warehouse_id": "w2", "quantity_on_hand": -3.0})),
	)
	repo.seed("Product", testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p-two", "cost_price": 5.0})))
	resp, err := NewService(reportsTestDeps(repo)).GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalValue != 35 || resp.NegativeStockRows != 1 {
		t.Fatalf("total = %v negative rows = %d, want 35 and 1", resp.TotalValue, resp.NegativeStockRows)
	}
}

// A product below zero overall is valued below zero, as the ledger holds it:
// the sales below zero already took their cost out of the inventory account.
// 2 here and -5 there at 5 are -15.
func TestGetInventoryValuation_ProductBelowZeroOverallIsValuedBelowZero(t *testing.T) {
	repo := newMockRepo()
	repo.seed("StockLevel",
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-short", "warehouse_id": "w1", "quantity_on_hand": 2.0})),
		testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-short", "warehouse_id": "w2", "quantity_on_hand": -5.0})),
	)
	repo.seed("Product", testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p-short", "cost_price": 5.0})))
	resp, err := NewService(reportsTestDeps(repo)).GetInventoryValuation(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if resp.TotalValue != -15 || resp.NegativeStockRows != 1 {
		t.Fatalf("total = %v negative rows = %d, want -15 and 1", resp.TotalValue, resp.NegativeStockRows)
	}
}

func TestDayBounds(t *testing.T) {
	loc, _ := time.LoadLocation("America/New_York")
	from, _ := dayStart("2024-03-10", loc)
	to, _ := dayEnd("2024-03-10", loc)
	if from.UTC().Format(time.RFC3339) != "2024-03-10T05:00:00Z" {
		t.Errorf("from = %v", from.UTC())
	}
	if to.UTC().Format(time.RFC3339Nano) != "2024-03-11T03:59:59.999999Z" {
		t.Errorf("to = %v", to.UTC())
	}
}

// fakeInventoryValuer is an inventory.lookup provider that values stock with
// a costing engine.
type fakeInventoryValuer struct {
	plugincaps.InventoryLookupPort
	valuation *plugincaps.InventoryValuation
	err       error
}

func (f fakeInventoryValuer) ValueInventory(context.Context, string, string) (*plugincaps.InventoryValuation, error) {
	return f.valuation, f.err
}

func TestGetInventoryValuation_UsesInventoryCostingMethod(t *testing.T) {
	seed := func() *mockEntityRepo {
		repo := newMockRepo()
		repo.seed("StockLevel",
			testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-fifo", "quantity_on_hand": 10.0})),
			testutil.NewStockLevel(testutil.WithFields(map[string]any{"product_id": "p-nolayers", "quantity_on_hand": 2.0})),
		)
		repo.seed("Product",
			// Product cost_price is the stale current cost; FIFO layers say 4.
			testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p-fifo", "cost_price": 9.0})),
			// Not valued by the engine (no cost layers): product cost is kept.
			testutil.NewProduct(testutil.WithFields(map[string]any{"id": "p-nolayers", "cost_price": 5.0})),
		)
		return repo
	}
	cases := []struct {
		name       string
		valuer     fakeInventoryValuer
		wantTotal  float64
		wantMethod string
		wantErr    bool
	}{
		{
			name: "engine method applied",
			valuer: fakeInventoryValuer{valuation: &plugincaps.InventoryValuation{
				Method: "fifo",
				Items: []plugincaps.InventoryValuationItem{
					{ProductID: "p-fifo", Quantity: 12, Value: 48},
					{ProductID: "p-nolayers", Quantity: 2, Value: 0},
				},
			}},
			wantTotal:  10*4 + 2*5,
			wantMethod: "fifo",
		},
		{
			name: "truncated movement replay falls back to recorded costs",
			valuer: fakeInventoryValuer{valuation: &plugincaps.InventoryValuation{
				Method: "fifo", Truncated: true,
				Items: []plugincaps.InventoryValuationItem{{ProductID: "p-fifo", Quantity: 12, Value: 48}},
			}},
			wantTotal:  10*9 + 2*5,
			wantMethod: "product_cost",
		},
		{
			name:    "engine failure is an error",
			valuer:  fakeInventoryValuer{err: errors.New("boom")},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := seed()
			svc := NewService(reportsTestDeps(repo)).(*DefaultReportService)
			valuer := tc.valuer
			valuer.InventoryLookupPort = plugincaps.NewCRUDInventoryLookup(repo)
			svc.inventory = valuer
			resp, err := svc.GetInventoryValuation(testCtx(), defaultParams())
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if resp.TotalValue != tc.wantTotal || resp.ValuationMethod != tc.wantMethod {
				t.Fatalf("total=%v method=%q, want %v %q", resp.TotalValue, resp.ValuationMethod, tc.wantTotal, tc.wantMethod)
			}
		})
	}
}
