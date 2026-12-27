package service

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type taxReportLookupRepo struct {
	*mockEntityRepo
	locked int
}

func (m *taxReportLookupRepo) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	rows, total, err := m.List(ctx, entity, filters, 0, 0)
	if err != nil {
		return nil, 0, err
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i]["id"].(string) < rows[j]["id"].(string) })
	rows = rows[offset:min(int(offset+limit), len(rows))]
	m.locked += len(rows)
	return rows, total, nil
}

func TestGenerateTaxReportFindsTheRequestedCalendarPeriod(t *testing.T) {
	repo := &taxReportLookupRepo{mockEntityRepo: newMockRepo()}
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 500; i++ {
		day := base.AddDate(0, 0, i).Format(time.DateOnly)
		repo.seed("TaxReport", map[string]any{
			"id": fmt.Sprintf("historical-%04d", i), "tenant_id": "tenant-test", "company_id": "company-test",
			"report_type": "vat_return", "period_start": day, "period_end": day, "status": "submitted",
		})
	}
	repo.seed("TaxReport", map[string]any{
		"id": "target", "tenant_id": "tenant-test", "company_id": "company-test", "report_type": "vat_return",
		"period_start": "2026-10-01T10:30:00Z", "period_end": "2026-10-31T10:30:00Z", "status": "draft",
	})
	svc := NewService(reportsTestDeps(repo))
	req := GenerateTaxReportRequest{ReportType: "vat_return", PeriodStart: "2026-10-01", PeriodEnd: "2026-10-31"}
	got, err := svc.GenerateTaxReport(testCtx(), req)
	if err != nil || got["id"] != "target" || repo.locked != 1 {
		t.Fatalf("refreshed %v after locking %d unrelated-or-target rows: %v", got, repo.locked, err)
	}
	got["status"] = "submitted"
	if _, err := svc.GenerateTaxReport(testCtx(), req); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("generating a submitted return returned %v", err)
	}
}

func TestGenerateTaxReportIncludesExemptPurchasesInTotal(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Invoice", map[string]any{
		"id": "bill", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "purchase",
		"status": "paid", "subtotal": 100.30, "tax": 7.02, "invoice_date": "2026-10-13T00:00:00Z", "currency": "USD",
		"items": []any{map[string]any{"subtotal": 70.20, "tax_amount": 7.02}, map[string]any{"subtotal": 30.10, "tax_amount": 0}},
	})
	got, err := NewService(reportsTestDeps(repo)).GenerateTaxReport(testCtx(), GenerateTaxReportRequest{
		ReportType: "vat_return", PeriodStart: "2026-10-01", PeriodEnd: "2026-10-31",
	})
	if err != nil || got["total_purchases"] != 100.30 {
		t.Fatalf("total purchases = %v, want 100.30: %v", got["total_purchases"], err)
	}
}

// Taxable and exempt sales are net of what was given back: a credit note's
// lines and a till return's lines come off the sales, as their tax comes off
// the output tax. Sales then add up to the revenue of the period.
func TestTaxSummarySalesAreNetOfCreditNotesAndReturns(t *testing.T) {
	const tenant, company = "tenant-test", "company-test"
	row := func(m map[string]any) map[string]any {
		m["tenant_id"], m["company_id"] = tenant, company
		return m
	}
	repo := newMockRepo()
	repo.seed("Invoice",
		row(map[string]any{"id": "inv", "invoice_type": "sales", "status": "partially_paid", "subtotal": 945.61, "tax": 104.39,
			"invoice_date": "2026-10-13T00:00:00Z", "items": []any{
				map[string]any{"subtotal": 745.61, "tax_amount": 104.39},
				map[string]any{"subtotal": 200.0, "tax_amount": 0.0},
			}}),
		row(map[string]any{"id": "cn", "invoice_type": "credit_note", "status": "paid", "subtotal": 199.12, "tax": 20.88,
			"invoice_date": "2026-10-13T00:00:00Z", "items": []any{
				map[string]any{"subtotal": 149.12, "tax_amount": 20.88},
				map[string]any{"subtotal": 50.0, "tax_amount": 0.0},
			}}),
		row(map[string]any{"id": "pos", "invoice_type": "sales", "status": "paid", "subtotal": 179.0, "tax": 21.99,
			"invoice_date": "2026-10-13T08:00:00Z", "items": []any{
				map[string]any{"line_total": "83.33", "tax_total": "11.67"},
				map[string]any{"line_total": "73.68", "tax_total": "10.32"},
			}}),
	)
	repo.seed("Return",
		row(map[string]any{"id": "ret", "status": "completed", "subtotal": 46.84, "tax": 5.16, "return_date": "2026-10-13T09:00:00Z",
			"items": []any{
				map[string]any{"subtotal": 36.84, "tax": 5.16},
				map[string]any{"subtotal": 10.0, "tax": 0.0},
			}}),
		// A voided return gave nothing back; a pending one has not yet.
		row(map[string]any{"id": "ret-voided", "status": "completed", "voided": true, "subtotal": 30.0, "tax": 4.2,
			"return_date": "2026-10-13T09:30:00Z", "items": []any{map[string]any{"subtotal": 30.0, "tax": 4.2}}}),
		row(map[string]any{"id": "ret-pending", "status": "pending", "subtotal": 30.0, "tax": 4.2,
			"return_date": "2026-10-13T09:30:00Z", "items": []any{map[string]any{"subtotal": 30.0, "tax": 4.2}}}),
	)
	stub := &ledgerArgsStub{rows: []plugincaps.FinanceLedgerAggregateRow{{AccountID: "vat", Credit: 110.0}}}
	stub.postingAccounts = map[string]string{"sales_tax_payable": "vat"}
	req := defaultParams()
	req.DateFrom, req.DateTo = "2026-10-13", "2026-10-13"
	tax, err := serviceWithLedger(repo, stub).GetTaxSummary(testCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	// Taxable: 745.61 + 83.33 + 73.68 - 149.12 (credit note) - 36.84 (return).
	if tax.TaxableSales != 716.66 {
		t.Errorf("taxable sales = %v, want 716.66", tax.TaxableSales)
	}
	// Exempt: 200 - 50 (credit note) - 10 (return).
	if tax.ExemptSales != 140 {
		t.Errorf("exempt sales = %v, want 140", tax.ExemptSales)
	}
	if tax.SalesInvoiceCount != 2 || tax.CreditNoteCount != 1 {
		t.Errorf("counts = %d sales / %d credit notes, want 2 / 1", tax.SalesInvoiceCount, tax.CreditNoteCount)
	}
}

// Ledger sums are rounded to the ledger's precision: no binary noise.
func TestTaxSummaryAmountsAreRounded(t *testing.T) {
	stub := &ledgerArgsStub{rows: []plugincaps.FinanceLedgerAggregateRow{
		{AccountID: "vat", Credit: 115.69}, {AccountID: "vat", Credit: 104.39}, {AccountID: "vat", Debit: 26.04},
		{AccountID: "in", Debit: 173.6},
	}}
	stub.postingAccounts = map[string]string{"sales_tax_payable": "vat", "input_tax": "in"}
	tax, err := serviceWithLedger(newMockRepo(), stub).GetTaxSummary(testCtx(), defaultParams())
	if err != nil {
		t.Fatal(err)
	}
	if tax.OutputTaxCollected != 194.04 || tax.InputTaxPaid != 173.6 || tax.NetTaxLiability != 20.44 {
		t.Errorf("output %v input %v net %v, want 194.04 / 173.6 / 20.44", tax.OutputTaxCollected, tax.InputTaxPaid, tax.NetTaxLiability)
	}
}

func TestReturnLinesTaxBase(t *testing.T) {
	taxable, exempt := returnLinesTaxBase(map[string]any{"subtotal": 100.0, "tax": 14.0}, 2)
	if taxable != 100 || exempt != 0 {
		t.Errorf("no lines, taxed: %v / %v", taxable, exempt)
	}
	taxable, exempt = returnLinesTaxBase(map[string]any{"items": []any{
		map[string]any{"subtotal": 36.84, "tax": 5.16}, map[string]any{"subtotal": 7.0, "tax": 0},
	}}, 2)
	if taxable != 36.84 || exempt != 7 {
		t.Errorf("lines: %v / %v, want 36.84 / 7", taxable, exempt)
	}
}

// "As of now" is now on the company's calendar: finance takes the report day
// from asOf's own calendar date, and after midnight in Cairo the UTC date is
// still yesterday, which left today's invoices out of the aging.
func TestAgingAsOfIsOnTheCompanyCalendar(t *testing.T) {
	lookup := &openItemsLookup{}
	company := map[string]any{"id": "company-test", "currency": "EGP", "timezone": "Pacific/Kiritimati"}
	if _, err := agingService(lookup, company).GetARAgingReport(testCtx(), defaultParams()); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Pacific/Kiritimati")
	if got, want := lookup.asOf.Format(time.DateOnly), time.Now().In(loc).Format(time.DateOnly); got != want {
		t.Fatalf("asOf day = %s (%s), want the company's day %s", got, lookup.asOf.Location(), want)
	}
}

// Cash in the safe is cash: moving a till float out of the safe changes
// neither the balance sheet's cash nor the cash flow.
func TestCashInSafeIsCash(t *testing.T) {
	accounts := statementAccounts([]plugincaps.FinanceLedgerAggregateRow{
		{AccountID: "drawer", AccountType: "asset", AccountSubtype: "cash", Debit: 500},
		{AccountID: "safe", AccountType: "asset", AccountSubtype: "cash_in_transit", Debit: 2000, Credit: 500},
		{AccountID: "equity", AccountType: "equity", AccountSubtype: "equity", Credit: 2000},
	})
	if bs := buildBalanceSheet(accounts, 0); bs.Assets.Current.Cash != 2000 || bs.Assets.Current.Other != 0 {
		t.Errorf("cash = %v other = %v, want 2000 / 0", bs.Assets.Current.Cash, bs.Assets.Current.Other)
	}
	float := statementAccounts([]plugincaps.FinanceLedgerAggregateRow{
		{AccountID: "drawer", AccountType: "asset", AccountSubtype: "cash", Debit: 500},
		{AccountID: "safe", AccountType: "asset", AccountSubtype: "cash_in_transit", Credit: 500},
	})
	if cf := buildCashFlow(float, 2000); cf.NetCashChange != 0 || cf.Operating.OtherWorkingCapital != 0 {
		t.Errorf("float move: net cash change %v, other working capital %v, want 0 / 0", cf.NetCashChange, cf.Operating.OtherWorkingCapital)
	}
}

// An invoice of a closed month that is voided later has its reversal dated in
// the later month, so its tax and revenue stay in the ledger of its own month
// and come off the later one. Its taxable base follows: the earlier month
// still shows the sale, the later month takes it off. A void inside the
// invoice's own month nets to nothing in both.
func TestTaxSummaryBasesFollowAVoidJournaledInALaterPeriod(t *testing.T) {
	const tenant, company = "tenant-test", "company-test"
	row := func(m map[string]any) map[string]any {
		m["tenant_id"], m["company_id"] = tenant, company
		return m
	}
	repo := newMockRepo()
	lines := []any{map[string]any{"subtotal": 87.72, "tax_amount": 12.28}}
	repo.seed("Invoice",
		row(map[string]any{"id": "sep-voided-in-oct", "invoice_type": "sales", "status": "cancelled", "subtotal": 87.72, "tax": 12.28,
			"invoice_date": "2026-09-10T00:00:00Z", "items": lines}),
		row(map[string]any{"id": "sep-voided-in-sep", "invoice_type": "sales", "status": "cancelled", "subtotal": 87.72, "tax": 12.28,
			"invoice_date": "2026-09-12T00:00:00Z", "items": lines}),
		// A cancelled draft was never journaled: no reversal, never counted.
		row(map[string]any{"id": "sep-cancelled-draft", "invoice_type": "sales", "status": "cancelled", "subtotal": 50.0, "tax": 7.0,
			"invoice_date": "2026-09-15T00:00:00Z", "items": []any{map[string]any{"subtotal": 50.0, "tax_amount": 7.0}}}),
		row(map[string]any{"id": "oct", "invoice_type": "sales", "status": "sent", "subtotal": 200.0, "tax": 28.0,
			"invoice_date": "2026-10-05T00:00:00Z", "items": []any{map[string]any{"subtotal": 200.0, "tax_amount": 28.0}}}),
	)
	repo.seed("JournalEntry",
		row(map[string]any{"id": "rev-1", "journal_type": "reversal", "reference_type": "invoice", "reference_id": "sep-voided-in-oct",
			"status": "posted", "journal_date": "2026-10-13T00:00:00Z"}),
		row(map[string]any{"id": "rev-2", "journal_type": "reversal", "reference_type": "invoice", "reference_id": "sep-voided-in-sep",
			"status": "posted", "journal_date": "2026-09-20T00:00:00Z"}),
	)
	stub := &ledgerArgsStub{}
	stub.postingAccounts = map[string]string{"sales_tax_payable": "vat"}
	summary := func(from, to string) (float64, int) {
		t.Helper()
		req := defaultParams()
		req.DateFrom, req.DateTo = from, to
		tax, err := serviceWithLedger(repo, stub).GetTaxSummary(testCtx(), req)
		if err != nil {
			t.Fatal(err)
		}
		return tax.TaxableSales, tax.SalesInvoiceCount
	}
	if taxable, count := summary("2026-09-01", "2026-09-30"); taxable != 87.72 || count != 1 {
		t.Errorf("September: taxable %v from %d invoices, want 87.72 from 1 (the invoice voided in October still stands)", taxable, count)
	}
	if taxable, count := summary("2026-10-01", "2026-10-31"); taxable != 112.28 || count != 1 {
		t.Errorf("October: taxable %v from %d invoices, want 200 - 87.72 = 112.28 from 1", taxable, count)
	}
	// Both months together: the void and its invoice cancel out.
	if taxable, _ := summary("2026-09-01", "2026-10-31"); taxable != 200 {
		t.Errorf("September and October: taxable %v, want 200", taxable)
	}
}

// The company's rules and workflows hear of a return that is generated, and of
// the draft that new figures replace.
func TestAGeneratedTaxReturnIsAnnounced(t *testing.T) {
	recorder := testutil.NewEventRecorder()
	registry, previous := crud.NewServiceRegistry(), crud.DefaultRegistry()
	registry.SetOutbox(testutil.BusOutbox{Bus: recorder.Bus})
	crud.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })

	svc := NewService(reportsTestDeps(newMockRepo()))
	req := GenerateTaxReportRequest{ReportType: "vat_return", PeriodStart: "2026-10-01", PeriodEnd: "2026-10-31"}
	made, err := svc.GenerateTaxReport(testCtx(), req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GenerateTaxReport(testCtx(), req); err != nil {
		t.Fatal(err)
	}
	told := recorder.Events()
	if len(told) != 2 {
		t.Fatalf("announced %+v, want a new return and its new figures", told)
	}
	for i, want := range []string{events.RecordCreated, events.RecordUpdated} {
		if change, _ := events.RecordChangeOf(told[i]); change != want || told[i].EntityID != made["id"] ||
			told[i].Payload["entity_type"] != "TaxReport" || told[i].Payload["report_type"] != "vat_return" {
			t.Errorf("event %d = %+v, want %s", i, told[i], want)
		}
	}
}
