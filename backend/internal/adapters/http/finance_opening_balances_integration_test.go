//go:build integration

package http_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

const openingDay = "2025-12-31"

// openingBooks is a trial balance of the old books: 5000 at the bank, 1300
// owed by customers, 900 of equipment, 600 owed to suppliers, a loan of 2000
// and the equity behind it.
func openingBooks() map[string]any {
	return map[string]any{
		"cutover_date": openingDay,
		"lines": []any{
			map[string]any{"label": "1010", "debit": 5000},
			map[string]any{"label": "accounts  receivable", "debit": 1300},
			map[string]any{"label": "Fixed Assets", "debit": 900},
			map[string]any{"label": "2000", "credit": 600},
			map[string]any{"label": "Long-term Loans", "credit": 2000},
			map[string]any{"label": "3000", "credit": 4600},
		},
		"documents": []any{
			map[string]any{"side": "receivable", "label": "Old Customer", "number": "INV-000007", "date": "2025-11-02", "due_date": "2025-12-02", "amount": 1000},
			map[string]any{"side": "receivable", "label": "C-2", "number": "A/88", "date": "2025-12-20", "due_date": "2026-01-19", "amount": 400},
			map[string]any{"side": "receivable", "kind": "credit", "label": "C-2", "number": "CR-3", "date": "2025-12-21", "amount": 100},
			map[string]any{"side": "payable", "label": "old supplier", "number": "SUP-55", "date": "2025-12-01", "due_date": "2025-12-31", "amount": 600},
		},
	}
}

type openingFixture struct {
	*financeBooks
	customer, second, supplier string
}

func newOpeningFixture(t *testing.T, authz plugincaps.AuthorizationPort) openingFixture {
	t.Helper()
	b := newFinanceBooks(t, authz)
	return openingFixture{
		financeBooks: b,
		customer:     b.create("Customer", map[string]any{"full_name": "Old Customer"}),
		second:       b.create("Customer", map[string]any{"full_name": "Second Customer", "customer_code": "C-2"}),
		supplier:     b.create("Vendor", map[string]any{"name": "Old Supplier"}),
	}
}

func openingProblems(row map[string]any) string {
	check, _ := row["check"].(map[string]any)
	var out []string
	for _, p := range conv.ExtractItems(check["problems"]) {
		problem := p.(map[string]any)
		out = append(out, crud.Stringify(problem["section"])+": "+crud.Stringify(problem["message"]))
	}
	return strings.Join(out, "\n")
}

func (f openingFixture) save(set map[string]any) map[string]any {
	f.t.Helper()
	saved := f.mustCall("saveOpeningBalances", set)
	if problems := openingProblems(saved); problems != "" {
		f.t.Fatalf("the draft has problems:\n%s", problems)
	}
	return saved
}

func (f openingFixture) post(set map[string]any) map[string]any {
	f.t.Helper()
	saved := f.save(set)
	posted := f.mustCall("postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]})
	if posted["status"] != "posted" {
		f.t.Fatalf("posted = %+v", posted)
	}
	return posted
}

func (f openingFixture) openingInvoices() map[string]map[string]any {
	f.t.Helper()
	rows, _, err := f.crud.List(f.ctx, "Invoice", map[string]any{"tenant_id": f.tenantID, "company_id": f.companyID, "is_opening": true, "deleted_at": nil, "__full_row": true}, 100, 0)
	f.must("list opening documents", err)
	out := map[string]map[string]any{}
	for _, row := range rows {
		number := crud.Stringify(row["supplier_invoice_ref"])
		if number == "" {
			number = crud.Stringify(row["invoice_number"])
		}
		out[number] = row
	}
	return out
}

func (f openingFixture) wantReconciled(step, asOf string) {
	f.t.Helper()
	rec, err := f.fin.GetSubledgerReconciliation(f.ctx, financetypes.SubledgerReconciliationRequest{AsOf: asOf})
	f.must("reconcile", err)
	if !rec.Balanced {
		f.t.Fatalf("%s: subledgers do not match the ledger: %+v", step, rec)
	}
}

func (f openingFixture) wantBooks(step, upTo string, want map[string]float64) {
	f.t.Helper()
	for code, v := range want {
		f.wantBalance(step, code, upTo, v)
	}
}

// Posting gives the books the trial balance that was typed, with every open
// document owed by its customer or to its supplier, and no revenue, expense
// or tax. A document is then settled like any other.
func TestOpeningBalancesGiveTheOldTrialBalance(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	saved := f.save(openingBooks())
	check := saved["check"].(map[string]any)
	if check["ready"] != true || amount(check, "debit") != 7200 || amount(check, "difference") != 0 {
		t.Fatalf("check = %+v, want 7200 on both sides and ready", check)
	}
	first := conv.ExtractItems(saved["documents"])[0].(map[string]any)
	if first["party_id"] != f.customer || first["party_name"] != "Old Customer" {
		t.Fatalf("document = %+v, want it matched to the customer by name", first)
	}
	if f.balance("1010", "") != 0 || len(f.openingInvoices()) != 0 {
		t.Fatal("saving the draft posted something")
	}
	f.mustCall("postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]})

	f.wantBooks("posted", openingDay, map[string]float64{
		"1010": 5000, "1100": 1300, "1500": 900, "2000": -600, "2500": -2000, "3000": -4600, "3900": 0, "4000": 0, "6900": 0, "2200": 0, "1250": 0,
	})
	f.wantBooks("nothing before the cutover date", "2025-12-30", map[string]float64{"1010": 0, "1100": 0, "2000": 0, "3000": 0})
	f.wantReconciled("posted", openingDay)
	pl, err := f.reports.GetProfitLoss(f.ctx, reportstypes.ReportRequest{TenantID: f.tenantID, CompanyID: f.companyID, DateFrom: "2025-01-01", DateTo: "2026-12-31"})
	f.must("profit and loss", err)
	if pl.TotalRevenue != 0 || pl.NetProfit != 0 {
		t.Fatalf("profit and loss = %+v, want nothing", pl)
	}
	if tax := f.taxSummary("2025-01-01", "2026-12-31"); tax.OutputTaxCollected != 0 || tax.InputTaxPaid != 0 || tax.SalesInvoiceCount != 0 || tax.PurchaseInvoiceCount != 0 || tax.TaxableSales != 0 || tax.ExemptSales != 0 {
		t.Fatalf("tax summary = %+v, want the opening documents left out", tax)
	}

	docs := f.openingInvoices()
	if len(docs) != 4 || crud.Stringify(docs["SUP-55"]["invoice_number"]) != "BILL-000001" {
		t.Fatalf("documents = %+v, want 4 with the bill in the bills' own series", docs)
	}
	old := docs["INV-000007"]
	if old["status"] != "sent" || amount(old, "balance_due") != 1000 || conv.ToTime(old["due_at"]).Format("2006-01-02") != "2025-12-02" || amount(old, "tax") != 0 {
		t.Fatalf("opening invoice = %+v", old)
	}
	if v := amount(f.get("Customer", f.customer), "account_balance"); v != 1000 {
		t.Fatalf("customer balance = %v, want 1000", v)
	}
	if v := amount(f.get("Vendor", f.supplier), "current_balance"); v != 600 {
		t.Fatalf("supplier balance = %v, want 600", v)
	}

	again := f.mustCall("postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]})
	if again["status"] != "posted" || f.balance("1010", "") != 5000 || len(f.openingInvoices()) != 4 {
		t.Fatalf("posting twice = %+v, bank %v", again, f.balance("1010", ""))
	}
	if _, err := f.call(f.ctx, "saveOpeningBalances", openingBooks()); !apperr.IsConflict(err) {
		t.Fatalf("changing posted balances = %v, want a conflict", err)
	}

	// The next invoice follows the old numbers, and a receipt settles the
	// opening one through the usual path.
	next := f.get("Invoice", f.issue("2026-01-05", 100, map[string]any{"customer_id": f.second}))
	if next["invoice_number"] != "INV-000008" {
		t.Fatalf("the next invoice is %v, want INV-000008", next["invoice_number"])
	}
	_, err = f.fin.Payments().Create(f.ctx, map[string]any{
		"payment_type": "receipt", "customer_id": f.customer, "status": "completed", "amount": 1000.0,
		"payment_method": "bank_transfer", "paid_at": "2026-01-10T10:00:00Z",
	})
	f.must("receive the old debt", err)
	if paid := f.get("Invoice", crud.Stringify(old["id"])); paid["status"] != "paid" || amount(paid, "balance_due") != 0 {
		t.Fatalf("opening invoice after its payment = %+v", paid)
	}
	f.wantReconciled("after a payment", "2026-01-31")
	if n := f.count(`SELECT count(*) FROM tax_entries WHERE tenant_id = $1 AND entity_id IN (SELECT id FROM invoices WHERE tenant_id = $1 AND is_opening)`, f.tenantID); n != 0 {
		t.Fatalf("the opening documents have %d tax entries", n)
	}
}

// A generic write can neither make an invoice an opening one nor turn one back.
func TestOpeningFlagIsNotWritable(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	f.post(openingBooks())
	forged := map[string]any{"invoice_type": "sales", "customer_id": f.second, "is_opening": true, "items": []any{map[string]any{"description": "x", "quantity": 1, "unit_price": 1}}}
	if _, err := f.fin.Invoices().Create(f.ctx, forged); !apperr.IsConflict(err) {
		t.Fatalf("creating an opening invoice = %v, want a conflict", err)
	}
	old := crud.Stringify(f.openingInvoices()["INV-000007"]["id"])
	if _, err := f.fin.Invoices().Update(f.ctx, old, map[string]any{"is_opening": false, "opening_balance_id": nil}); err == nil {
		t.Fatal("an opening invoice was turned into another one")
	}
	if _, err := f.fin.Invoices().Update(f.ctx, old, map[string]any{"notes": "Chase in January"}); err != nil {
		t.Fatalf("a note on an opening invoice = %v", err)
	}
	if v := f.balance("1100", openingDay); v != 1300 {
		t.Fatalf("receivables = %v after an edit, want 1300", v)
	}
	if n := f.count(`SELECT count(*) FROM journals WHERE tenant_id = $1 AND reference_id = $2`, f.tenantID, old); n != 1 {
		t.Fatalf("the opening invoice has %d journals, want 1", n)
	}
	// Cancelling one takes its own balance back and nothing else.
	if _, err := f.fin.Invoices().Update(f.ctx, old, map[string]any{"status": "cancelled"}); err != nil {
		t.Fatalf("cancelling an opening invoice = %v", err)
	}
	f.wantBooks("cancelled", "", map[string]float64{"1100": 300, "3900": 1000})
	f.wantReconciled("cancelled", "2026-12-31")
}

// Taking opening balances back leaves nothing of them on any day, keeps the
// figures as a draft, and lets the corrected set use the same numbers.
func TestOpeningBalancesAreReversible(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	posted := f.post(openingBooks())
	if _, err := f.call(f.ctx, "reverseOpeningBalances", map[string]any{"id": posted["id"], "reason": " "}); apperr.HTTPStatus(err) >= 500 || err == nil {
		t.Fatalf("no reason = %v, want a validation error", err)
	}
	payment, err := f.fin.Payments().Create(f.ctx, map[string]any{
		"payment_type": "receipt", "customer_id": f.customer, "status": "completed", "amount": 10.0,
		"payment_method": "bank_transfer", "paid_at": "2026-01-10T10:00:00Z",
	})
	f.must("receive a payment", err)
	if _, err := f.call(f.ctx, "reverseOpeningBalances", map[string]any{"id": posted["id"], "reason": "Wrong bank balance"}); !apperr.IsConflict(err) || !strings.Contains(err.Error(), "INV-000007") {
		t.Fatalf("taking back a paid opening invoice = %v, want a conflict naming it", err)
	}
	f.wantBalance("the refusal changed nothing", "3000", "", -4600)
	_, err = f.fin.VoidPaymentAccounting(f.ctx, financetypes.VoidPaymentAccountingRequest{PaymentID: crud.Stringify(payment["id"]), Reason: "test"})
	f.must("void the payment", err)

	draft := f.mustCall("reverseOpeningBalances", map[string]any{"id": posted["id"], "reason": "Wrong bank balance"})
	reversed, _ := draft["reversed"].(map[string]any)
	if draft["status"] != "draft" || draft["id"] == posted["id"] || reversed["reason"] != "Wrong bank balance" || openingProblems(draft) != "" {
		t.Fatalf("after taking it back = %+v, want a clean draft of the same figures", draft)
	}
	none := map[string]float64{"1010": 0, "1100": 0, "1500": 0, "2000": 0, "2500": 0, "3000": 0, "3900": 0}
	f.wantBooks("taken back", openingDay, none)
	f.wantBooks("taken back", "", none)
	f.wantReconciled("taken back", openingDay)
	if n := len(f.openingInvoices()); n != 0 {
		t.Fatalf("%d opening documents are left", n)
	}
	if v := amount(f.get("Customer", f.customer), "account_balance"); v != 0 {
		t.Fatalf("customer balance = %v, want 0", v)
	}
	if _, err := f.call(f.ctx, "reverseOpeningBalances", map[string]any{"id": posted["id"], "reason": "again"}); err == nil {
		t.Fatal("taken back twice")
	}

	fixed := openingBooks()
	fixed["revision"] = draft["revision"]
	fixed["lines"].([]any)[0].(map[string]any)["debit"] = 5100
	fixed["lines"].([]any)[5].(map[string]any)["credit"] = 4700
	f.post(fixed)
	f.wantBooks("posted again", openingDay, map[string]float64{"1010": 5100, "1100": 1300, "2000": -600, "3000": -4700, "3900": 0})
	f.wantReconciled("posted again", openingDay)
}

func TestOpeningBalancesInAClosedPeriod(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	posted := f.post(openingBooks())
	f.exec(f.ctx, `INSERT INTO fiscal_periods (id, tenant_id, company_id, name, start_date, end_date, status)
		VALUES ($1, $2, $3, 'FY 2025', '2025-01-01', '2025-12-31', 'locked')`, uuid.NewString(), f.tenantID, f.companyID)
	if _, err := f.call(f.ctx, "reverseOpeningBalances", map[string]any{"id": posted["id"], "reason": "late"}); err == nil {
		t.Fatal("opening balances of a locked period were taken back")
	}
	f.wantBalance("untouched", "1010", "", 5000)
	if n := len(f.openingInvoices()); n != 4 {
		t.Fatalf("%d opening documents, want 4 still", n)
	}
}

// Whatever would leave the books wrong keeps the draft from posting, and says
// which row it is.
func TestOpeningBalanceProblems(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	for name, tc := range map[string]struct {
		change func(set map[string]any, lines, documents []any)
		want   string
	}{
		"an unknown account":          {func(_ map[string]any, l, _ []any) { l[2].(map[string]any)["label"] = "Van" }, `lines: No account here is called "Van"`},
		"an unknown customer":         {func(_ map[string]any, _, d []any) { d[0].(map[string]any)["label"] = "Nobody" }, `documents: No customer here is called "Nobody"`},
		"documents short of the line": {func(_ map[string]any, _, d []any) { d[0].(map[string]any)["amount"] = 900 }, "totals: Accounts receivable is 1300.00"},
		"tax of the returns here":     {func(_ map[string]any, l, _ []any) { l[4].(map[string]any)["label"] = "2200" }, "lines: 2200 Sales Tax Payable is for tax that goes onto the returns"},
		"a document after the cutover": {func(_ map[string]any, _, d []any) { d[0].(map[string]any)["date"] = "2026-01-01" },
			"documents: The invoice is dated after the cutover date"},
		"a number entered twice": {func(_ map[string]any, _, d []any) { d[1].(map[string]any)["number"] = "INV-000007" }, "documents: Number INV-000007 is entered twice."},
		"due before its date":    {func(_ map[string]any, _, d []any) { d[3].(map[string]any)["due_date"] = "2025-11-01" }, "documents: The due date is before the bill's date."},
		"a fraction of a cent":   {func(_ map[string]any, l, _ []any) { l[0].(map[string]any)["debit"] = 5000.001 }, "lines: Use at most 2 digits"},
		"a future day":           {func(set map[string]any, _, _ []any) { set["cutover_date"] = "2099-01-01" }, "date: The cutover date is in the future."},
		"no exchange rate": {func(_ map[string]any, _, d []any) { d[0].(map[string]any)["currency"] = "EUR" },
			"documents: "},
	} {
		t.Run(name, func(t *testing.T) {
			set := openingBooks()
			if current := f.mustCall("getOpeningBalances", map[string]any{}); current["status"] == "draft" {
				set["revision"] = current["revision"]
			}
			tc.change(set, set["lines"].([]any), set["documents"].([]any))
			saved := f.mustCall("saveOpeningBalances", set)
			if problems := openingProblems(saved); !strings.Contains(problems, tc.want) {
				t.Fatalf("problems = %q, want %q", problems, tc.want)
			}
			if _, err := f.call(f.ctx, "postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]}); err == nil {
				t.Fatal("it was posted all the same")
			}
		})
	}
	if n := f.count(`SELECT count(*) FROM journals WHERE tenant_id = $1`, f.tenantID); n != 0 {
		t.Fatalf("the refused drafts left %d journals", n)
	}
	saved := f.mustCall("getOpeningBalances", map[string]any{})
	if _, err := f.call(f.ctx, "saveOpeningBalances", openingBooks()); !apperr.IsConflict(err) {
		t.Fatalf("saving over a newer draft = %v, want a conflict", err)
	}
	gone := f.mustCall("discardOpeningBalances", map[string]any{"id": saved["id"]})
	if gone["status"] != "none" {
		t.Fatalf("after discarding = %+v", gone)
	}
}

// A trial balance whose sides differ posts only when that is confirmed, and
// the difference stays on opening balance equity. Receivables and payables
// that are left out of it come from the documents.
func TestOpeningBalanceDifferenceNeedsConfirming(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	set := openingBooks()
	set["lines"] = []any{map[string]any{"account_id": f.account("1010"), "debit": 5000}}
	saved := f.save(set)
	if v := amount(saved["check"].(map[string]any), "difference"); v != 5700 {
		t.Fatalf("difference = %v, want 5000 + 1300 - 600", v)
	}
	post := map[string]any{"id": saved["id"], "revision": saved["revision"]}
	if _, err := f.call(f.ctx, "postOpeningBalances", post); err == nil || !strings.Contains(err.Error(), "5700.00") {
		t.Fatalf("posting with a difference = %v, want it refused", err)
	}
	post["accept_difference"] = true
	f.mustCall("postOpeningBalances", post)
	f.wantBooks("posted", openingDay, map[string]float64{"1010": 5000, "1100": 1300, "2000": -600, "3900": -5700})
	f.wantReconciled("posted", openingDay)
}

// Opening stock that came in with the products is part of the trial balance:
// only what is missing of it is posted.
func TestOpeningStockIsNotPostedTwice(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	poster, err := pluginkit.ResolveCapability(f.ctx, f.deps.Registry, pluginkit.FinancePostCapability)
	f.must("poster", err)
	_, err = poster.PostJournalEntry(f.ctx, plugincaps.JournalEntryRequest{
		CompanyID: f.companyID, Date: conv.ToTime("2026-01-02"), DedupeKey: "opening-stock", ReferenceType: "stock_adjustment", ReferenceID: "p1",
		Lines: []plugincaps.JournalLine{{AccountID: "inventory", Debit: 700}, {AccountID: plugincaps.OpeningBalanceEquityAccount, Credit: 700}},
	})
	f.must("opening stock", err)
	set := openingBooks()
	set["lines"] = append(set["lines"].([]any), map[string]any{"label": "1200", "debit": 800}, map[string]any{"label": "3100", "credit": 800})
	saved := f.save(set)
	if stock := saved["check"].(map[string]any)["stock"].(map[string]any); amount(stock, "booked") != 700 || amount(stock, "posted") != 100 {
		t.Fatalf("stock = %+v, want 100 left to post", stock)
	}
	f.mustCall("postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]})
	f.wantBooks("posted", "", map[string]float64{"1200": 800, "3100": -800, "3900": 0})
}

func TestOpeningBalancesInAForeignCurrency(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	f.exec(f.ctx, `UPDATE companies SET settings = COALESCE(settings, '{}'::jsonb) || '{"finance":{"document_currencies":["EUR"]}}'::jsonb WHERE id = $1`, f.companyID)
	saved := f.save(map[string]any{
		"cutover_date": openingDay,
		"lines":        []any{map[string]any{"label": "1100", "debit": 125}, map[string]any{"label": "3000", "credit": 125}},
		"documents": []any{map[string]any{"side": "receivable", "party_id": f.customer, "number": "E-1", "date": "2025-12-01",
			"currency": "eur", "rate": 1.25, "amount": 100}},
	})
	f.mustCall("postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]})
	doc := f.openingInvoices()["E-1"]
	if doc["currency"] != "EUR" || amount(doc, "balance_due") != 100 || amount(doc, "exchange_rate") != 1.25 {
		t.Fatalf("foreign opening invoice = %+v", doc)
	}
	f.wantBooks("posted", openingDay, map[string]float64{"1100": 125, "3000": -125, "3900": 0})
	f.wantReconciled("posted", openingDay)
}

func TestOpeningBalancesPostedAtTheSameTime(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	saved := f.save(openingBooks())
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = f.call(f.ctx, "postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]})
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("posting at the same time = %v", err)
		}
	}
	f.wantBalance("posted once", "1010", "", 5000)
	if n := len(f.openingInvoices()); n != 4 {
		t.Fatalf("%d opening documents, want 4", n)
	}
}

func TestOpeningBalancesOfAnotherTenantAreNotFound(t *testing.T) {
	f := newOpeningFixture(t, permissiveIntegrationAuthPort{})
	saved := f.save(openingBooks())
	other := newFinanceBooks(t, permissiveIntegrationAuthPort{})
	if got := other.mustCall("getOpeningBalances", map[string]any{}); got["status"] != "none" {
		t.Fatalf("another tenant sees %+v", got)
	}
	for name, payload := range map[string]map[string]any{
		"postOpeningBalances":    {"id": saved["id"], "revision": 1},
		"discardOpeningBalances": {"id": saved["id"]},
		"reverseOpeningBalances": {"id": saved["id"], "reason": "x"},
	} {
		if _, err := other.call(other.ctx, name, payload); !apperr.IsNotFound(err) {
			t.Fatalf("%s from another tenant = %v, want not found", name, err)
		}
	}
	// Another tenant's customer cannot be put on a document either.
	set := map[string]any{"cutover_date": openingDay, "documents": []any{
		map[string]any{"side": "receivable", "party_id": f.customer, "number": "X", "date": "2025-12-01", "amount": 5}}}
	if problems := openingProblems(other.mustCall("saveOpeningBalances", set)); !strings.Contains(problems, "no longer exists") {
		t.Fatalf("a foreign customer: problems = %q", problems)
	}
}

// noInvoicesAuthPort is a role that keeps journals but issues no invoices.
type noInvoicesAuthPort struct{ permissiveIntegrationAuthPort }

func (noInvoicesAuthPort) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "invoice" {
		return apperr.Forbidden("invoice")
	}
	return nil
}

func TestOpeningDocumentsNeedTheInvoicePermission(t *testing.T) {
	f := newOpeningFixture(t, noInvoicesAuthPort{})
	saved := f.save(openingBooks())
	if _, err := f.call(f.ctx, "postOpeningBalances", map[string]any{"id": saved["id"], "revision": saved["revision"]}); !apperr.IsForbidden(err) {
		t.Fatalf("posting documents without invoice:create = %v, want forbidden", err)
	}
	f.wantBalance("nothing posted", "1010", "", 0)
}
