package service

import (
	"fmt"
	"math"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/reports/types"
)

// ledgerFixture is a two-month company (Asia/Riyadh) whose ledger, invoices
// and payments describe the same events:
//
//	Jan 05  capital 10,000 paid in                  (cash in 10,000)
//	Jan 10  INV-1 sales 1,000 + VAT 140, Net 30
//	Jan 15  BILL-1 purchases 500 + input VAT 70
//	Jan 20  600 received on INV-1                   (cash in 600)
//	Feb 03  INV-2 USD 100 @ 3.75 = 375, no VAT
//	Feb 10  CN-1 credit note on INV-1: 100 + VAT 14
//	Feb 15  300 paid on BILL-1                      (cash out 300)
//	Feb 20  50 cash refund to a customer            (cash out 50)
//	Feb 25  rent 200                                (cash out 200)
func ledgerFixture() *mockEntityRepo {
	repo := newMockRepo()
	scope := func(m map[string]any) map[string]any {
		m["tenant_id"] = "tenant-test"
		m["company_id"] = "company-test"
		return m
	}
	repo.seed("Company", map[string]any{"id": "company-test", "timezone": "Asia/Riyadh"})

	accounts := map[string][2]string{ // id -> type, name
		"cash":    {"asset", "Cash"},
		"ar":      {"asset", "Accounts Receivable"},
		"vat_in":  {"asset", "Input VAT"},
		"ap":      {"liability", "Accounts Payable"},
		"vat_out": {"liability", "VAT Payable"},
		"capital": {"equity", "Capital"},
		"sales":   {"revenue", "Sales"},
		"purch":   {"expense", "Purchases"},
		"rent":    {"expense", "Rent"},
	}
	subtypes := map[string]string{
		"cash": "cash", "ar": "accounts_receivable", "vat_in": "input_tax", "ap": "accounts_payable",
		"vat_out": "tax_payable", "capital": "equity", "sales": "sales_revenue", "purch": "cost_of_goods_sold",
		"rent": "rent_expense",
	}
	for id, a := range accounts {
		repo.seed("Account", scope(map[string]any{
			"id": id, "account_type": a[0], "account_name": a[1], "account_subtype": subtypes[id],
			"created_at": "2020-01-01T00:00:00Z",
		}))
	}

	n := 0
	// source is the line's source document kind, as finance's
	// AggregateLedgerSources reports it.
	line := func(date, account string, debit, credit float64, source ...string) {
		n++
		row := scope(map[string]any{
			"id": fmt.Sprintf("tl-%d", n), "account_id": account, "account_name": accounts[account][1],
			"account_type": accounts[account][0], "account_subtype": subtypes[account], "debit": debit, "credit": credit,
			"transaction_date": date + "T00:00:00Z",
		})
		if len(source) > 0 {
			row["source"] = source[0]
		}
		repo.seed("TransactionLedger", row)
	}
	line("2026-01-05", "cash", 10000, 0)
	line("2026-01-05", "capital", 0, 10000)
	line("2026-01-10", "ar", 1140, 0)
	line("2026-01-10", "sales", 0, 1000)
	line("2026-01-10", "vat_out", 0, 140, "sales")
	line("2026-01-15", "purch", 500, 0)
	line("2026-01-15", "vat_in", 70, 0, "purchase")
	line("2026-01-15", "ap", 0, 570)
	line("2026-01-20", "cash", 600, 0)
	line("2026-01-20", "ar", 0, 600)
	line("2026-02-03", "ar", 375, 0)
	line("2026-02-03", "sales", 0, 375)
	line("2026-02-10", "sales", 100, 0)
	line("2026-02-10", "vat_out", 14, 0, "credit_note")
	line("2026-02-10", "ar", 0, 114)
	line("2026-02-15", "ap", 300, 0)
	line("2026-02-15", "cash", 0, 300)
	line("2026-02-20", "sales", 50, 0)
	line("2026-02-20", "cash", 0, 50)
	line("2026-02-25", "rent", 200, 0)
	line("2026-02-25", "cash", 0, 200)

	repo.seed("Invoice",
		scope(map[string]any{"id": "inv-1", "invoice_type": "sales", "status": "partially_paid",
			"invoice_date": "2026-01-10T00:00:00Z", "payment_terms": "Net 30",
			"subtotal": 1000.0, "tax": 140.0, "total": 1140.0, "amount_paid": 600.0, "balance_due": 540.0}),
		scope(map[string]any{"id": "inv-2", "invoice_type": "", "status": "sent",
			"invoice_date": "2026-02-03T00:00:00Z", "due_at": "2026-03-05T00:00:00Z",
			"subtotal": 100.0, "tax": 0.0, "total": 100.0, "exchange_rate": 3.75}),
		scope(map[string]any{"id": "cn-1", "invoice_type": "credit_note", "status": "sent",
			"invoice_date": "2026-02-10T00:00:00Z", "subtotal": -100.0, "tax": -14.0, "total": -114.0}),
		scope(map[string]any{"id": "bill-1", "invoice_type": "purchase", "status": "partially_paid",
			"invoice_date": "2026-01-15T00:00:00Z", "subtotal": 500.0, "tax": 70.0, "total": 570.0,
			"amount_paid": 300.0, "balance_due": 270.0}),
		scope(map[string]any{"id": "inv-draft", "invoice_type": "sales", "status": "draft",
			"invoice_date": "2026-01-12T00:00:00Z", "subtotal": 5000.0, "tax": 700.0, "total": 5700.0}),
	)
	repo.seed("Payment",
		scope(map[string]any{"id": "pay-capital", "status": "completed", "direction": "in", "payment_type": "receipt",
			"amount": 10000.0, "paid_at": "2026-01-05T09:00:00Z"}),
		scope(map[string]any{"id": "pay-inv-1", "status": "completed", "direction": "in", "payment_type": "receipt",
			"amount": 600.0, "paid_at": "2026-01-20T09:00:00Z", "reference_type": "invoice", "reference_id": "inv-1"}),
		scope(map[string]any{"id": "pay-bill-1", "status": "completed", "direction": "out", "payment_type": "disbursement",
			"amount": 300.0, "paid_at": "2026-02-15T09:00:00Z", "reference_type": "invoice", "reference_id": "bill-1"}),
		scope(map[string]any{"id": "pay-refund", "status": "completed", "direction": "out", "payment_type": "refund",
			"amount": 50.0, "paid_at": "2026-02-20T09:00:00Z"}),
		scope(map[string]any{"id": "pay-rent", "status": "completed", "direction": "out", "payment_type": "expense",
			"amount": 200.0, "paid_at": "2026-02-25T09:00:00Z"}),
		scope(map[string]any{"id": "pay-failed", "status": "failed", "direction": "in", "amount": 999.0,
			"paid_at": "2026-02-26T09:00:00Z"}),
	)
	return repo
}

func period(from, to string) types.ReportRequest {
	req := defaultParams()
	req.DateFrom, req.DateTo = from, to
	return req
}

func near(a, b float64) bool { return math.Abs(a-b) < 0.005 }

func TestReports_AgreeWithTheLedger(t *testing.T) {
	svc := NewService(reportsTestDeps(ledgerFixture()))
	ctx := testCtx()

	// Trial balance over both months balances.
	tb, err := svc.GetTrialBalance(ctx, period("2026-01-01", "2026-02-28"))
	if err != nil {
		t.Fatal(err)
	}
	if !tb.IsBalanced || !near(tb.TotalDebit, tb.TotalCredit) || !near(tb.TotalDebit, 11621) {
		t.Errorf("trial balance debit %v credit %v, want 11621 both (the net balances)", tb.TotalDebit, tb.TotalCredit)
	}

	// P&L per month.
	jan, err := svc.GetProfitLoss(ctx, period("2026-01-01", "2026-01-31"))
	if err != nil {
		t.Fatal(err)
	}
	feb, err := svc.GetProfitLoss(ctx, period("2026-02-01", "2026-02-28"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(jan.TotalRevenue, 1000) || !near(jan.NetProfit, 500) {
		t.Errorf("Jan P&L = %+v, want revenue 1000 net 500", jan)
	}
	if !near(jan.TotalCOGS, 500) || !near(jan.GrossProfit, 500) {
		t.Errorf("Jan P&L = %+v, want purchases 500 as cost of sales, gross profit 500", jan)
	}
	if !near(feb.TotalRevenue, 225) || !near(feb.TotalExpenses, 200) || !near(feb.Expenses.Rent, 200) || !near(feb.NetProfit, 25) {
		t.Errorf("Feb P&L = %+v, want revenue 225 (375 - 100 credit note - 50 refund), rent 200, net 25", feb)
	}

	// Balance sheets balance at both month ends; a period start is ignored and
	// (the fiscal year starting in January) this year's profit is the
	// cumulative P&L.
	for _, asOf := range []struct {
		from, to string
		earnings float64
		assets   float64
	}{
		{"2026-01-01", "2026-01-31", 500, 10000 + 540 + 600 + 70},
		{"2026-02-01", "2026-02-28", 525, 10050 + 801 + 70},
	} {
		bs, err := svc.GetBalanceSheet(ctx, period(asOf.from, asOf.to))
		if err != nil {
			t.Fatal(err)
		}
		if !bs.IsBalanced || !near(bs.TotalAssets, bs.TotalLiabilitiesAndEquity) || len(bs.Unclassified) != 0 {
			t.Errorf("balance sheet %s unbalanced: %+v", asOf.to, bs)
		}
		if !near(bs.Equity.CurrentYearProfit, asOf.earnings) || !near(bs.Equity.RetainedEarnings, 0) || !near(bs.TotalAssets, asOf.assets) {
			t.Errorf("balance sheet %s = %+v, want earnings %v assets %v", asOf.to, bs, asOf.earnings, asOf.assets)
		}
	}
	both, err := svc.GetProfitLoss(ctx, period("2026-01-01", "2026-02-28"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(both.NetProfit, jan.NetProfit+feb.NetProfit) {
		t.Errorf("P&L Jan+Feb %v != Jan %v + Feb %v", both.NetProfit, jan.NetProfit, feb.NetProfit)
	}

	// Cash flow: its sections add up to the movement of the cash account.
	cf, err := svc.GetCashFlow(ctx, period("2026-01-01", "2026-02-28"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(cf.NetCashChange, 10050) || !near(cf.Operating.Total+cf.Investing.Total+cf.Financing.Total, cf.NetCashChange) {
		t.Errorf("cash flow = %+v, want net 10050 (cash account) from its sections", cf)
	}
	if !near(cf.Operating.NetIncome, 525) || !near(cf.Operating.Receivables, -801) || !near(cf.Operating.Payables, 270) ||
		!near(cf.Operating.Total, 50) || !near(cf.Financing.Equity, 10000) {
		t.Errorf("cash flow sections = %+v, want net income 525, receivables -801, payables 270, operating 50, equity 10000", cf)
	}
	if !near(cf.OpeningCash, 0) || !near(cf.ClosingCash, 10050) {
		t.Errorf("cash flow opening %v closing %v, want 0 and 10050", cf.OpeningCash, cf.ClosingCash)
	}
	feb2, err := svc.GetCashFlow(ctx, period("2026-02-01", "2026-02-28"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(feb2.OpeningCash, 10600) || !near(feb2.NetCashChange, -550) || !near(feb2.ClosingCash, 10050) {
		t.Errorf("Feb cash flow = %+v, want opening 10600, change -550, closing 10050", feb2)
	}

	// Tax: invoice-side VAT agrees with the VAT accounts each month.
	for _, c := range []struct {
		from, to        string
		output, input   float64
		invOut, cnTax   float64
		taxableSales    float64
		salesInvoiceCnt int
	}{
		{"2026-01-01", "2026-01-31", 140, 70, 140, 0, 1000, 1},
		// February's only sales invoice carries no tax: its 375 (100 at 3.75)
		// is exempt sales, not taxable. The credit note on January's invoice
		// takes its 100 off February's taxable sales, as its tax comes off
		// February's output tax.
		{"2026-02-01", "2026-02-28", -14, 0, 0, 14, -100, 1},
	} {
		tax, err := svc.GetTaxSummary(ctx, period(c.from, c.to))
		if err != nil {
			t.Fatal(err)
		}
		if !near(tax.OutputTaxCollected, c.output) || !near(tax.InputTaxPaid, c.input) {
			t.Errorf("tax %s ledger = out %v in %v, want %v/%v", c.from, tax.OutputTaxCollected, tax.InputTaxPaid, c.output, c.input)
		}
		if !near(tax.InvoiceTaxCollected-tax.CreditNoteTax, tax.OutputTaxCollected) || !near(tax.InvoiceTaxPaid, tax.InputTaxPaid) ||
			!near(tax.InvoiceTaxCollected, c.invOut) || !near(tax.CreditNoteTax, c.cnTax) {
			t.Errorf("tax %s invoices (%v - %v credit, %v input) disagree with ledger (%v, %v)", c.from,
				tax.InvoiceTaxCollected, tax.CreditNoteTax, tax.InvoiceTaxPaid, tax.OutputTaxCollected, tax.InputTaxPaid)
		}
		if c.from == "2026-02-01" && !near(tax.ExemptSales, 375) {
			t.Errorf("tax %s exempt sales %v, want 375", c.from, tax.ExemptSales)
		}
		if !near(tax.TaxableSales, c.taxableSales) || tax.SalesInvoiceCount != c.salesInvoiceCnt {
			t.Errorf("tax %s taxable sales %v (%d invoices), want %v (%d)", c.from, tax.TaxableSales, tax.SalesInvoiceCount, c.taxableSales, c.salesInvoiceCnt)
		}
	}
}

// A date-picker invoice date is midnight UTC; west of UTC it must still land
// in its own calendar month.
func TestGetTaxSummary_InvoiceCalendarDateWestOfUTC(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Company", map[string]any{"id": "company-test", "timezone": "America/New_York"})
	repo.seed("Invoice",
		map[string]any{"id": "first", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales",
			"status": "sent", "tax": 10.0, "subtotal": 100.0, "invoice_date": "2026-02-01T00:00:00Z"},
		map[string]any{"id": "next", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales",
			"status": "sent", "tax": 99.0, "subtotal": 990.0, "invoice_date": "2026-03-01T00:00:00Z"},
		map[string]any{"id": "prev", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales",
			"status": "sent", "tax": 77.0, "subtotal": 770.0, "invoice_date": "2026-01-31T00:00:00Z"},
	)
	tax, err := NewService(reportsTestDeps(repo)).GetTaxSummary(testCtx(), period("2026-02-01", "2026-02-28"))
	if err != nil {
		t.Fatal(err)
	}
	if tax.TaxableSales != 100 || tax.SalesInvoiceCount != 1 {
		t.Fatalf("Feb taxable sales = %v (%d invoices), want only the Feb 1 invoice", tax.TaxableSales, tax.SalesInvoiceCount)
	}
}

// The tax lines come from the same ledger lines as the headline, by source
// document: a POS sale and its void net out on the sales line, a POS return
// and a credit note give tax back, a manual VAT journal is its own line, and
// the lines add up to the headline.
func TestGetTaxSummary_BreakdownReconcilesToLedger(t *testing.T) {
	repo := newMockRepo()
	repo.seed("Company", map[string]any{"id": "company-test", "timezone": "UTC"})
	n := 0
	vat := func(account string, debit, credit float64, source string) {
		n++
		repo.seed("TransactionLedger", map[string]any{
			"id": fmt.Sprintf("tl-%d", n), "tenant_id": "tenant-test", "company_id": "company-test",
			"account_id": account, "debit": debit, "credit": credit, "source": source,
			"transaction_date": "2026-03-10T00:00:00Z",
		})
	}
	vat("vat_out", 0, 140, "sales")      // invoice INV-1
	vat("vat_out", 0, 15, "sale")        // POS sale S-1
	vat("vat_out", 0, 6, "sale")         // POS sale S-2 ...
	vat("vat_out", 6, 0, "sale")         // ... voided
	vat("vat_out", 3, 0, "return")       // POS return on S-1
	vat("vat_out", 14, 0, "credit_note") // credit note on INV-1
	vat("vat_out", 0, 8, "deposit")      // deposit whose tax is due now ...
	vat("vat_out", 3, 0, "deposit")      // ... partly invoiced
	vat("vat_out", 2, 0, "manual")       // manual correction
	vat("vat_in", 70, 0, "purchase")     // bill
	vat("vat_in", 5, 0, "expense")       // expense
	vat("vat_in", 0, 1, "journal")       // reversed manual journal
	repo.seed("Invoice",
		map[string]any{"id": "inv-1", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales",
			"status": "sent", "tax": 140.0, "subtotal": 1000.0, "invoice_date": "2026-03-10T00:00:00Z"},
		map[string]any{"id": "inv-s2", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "sales",
			"status": "voided", "tax": 6.0, "subtotal": 40.0, "invoice_date": "2026-03-10T00:00:00Z"},
		map[string]any{"id": "cn-1", "tenant_id": "tenant-test", "company_id": "company-test", "invoice_type": "credit_note",
			"status": "sent", "tax": -14.0, "subtotal": -100.0, "invoice_date": "2026-03-10T00:00:00Z"},
	)

	tax, err := NewService(reportsTestDeps(repo)).GetTaxSummary(testCtx(), period("2026-03-01", "2026-03-31"))
	if err != nil {
		t.Fatal(err)
	}
	if !near(tax.OutputTaxCollected, 141) || !near(tax.InputTaxPaid, 74) || !near(tax.NetTaxLiability, 67) {
		t.Fatalf("headline = out %v in %v net %v, want 141/74/67", tax.OutputTaxCollected, tax.InputTaxPaid, tax.NetTaxLiability)
	}
	if !near(tax.InvoiceTaxCollected, 155) || !near(tax.CreditNoteTax, 17) || !near(tax.DepositTax, 5) || !near(tax.OtherOutputTax, -2) {
		t.Errorf("output lines = sales %v, returns %v, deposits %v, other %v; want 155/17/5/-2", tax.InvoiceTaxCollected, tax.CreditNoteTax, tax.DepositTax, tax.OtherOutputTax)
	}
	if !near(tax.InvoiceTaxPaid, 75) || !near(tax.OtherInputTax, -1) {
		t.Errorf("input lines = purchases %v, other %v; want 75/-1", tax.InvoiceTaxPaid, tax.OtherInputTax)
	}
	if !near(tax.InvoiceTaxCollected-tax.CreditNoteTax+tax.DepositTax+tax.OtherOutputTax, tax.OutputTaxCollected) ||
		!near(tax.InvoiceTaxPaid+tax.OtherInputTax, tax.InputTaxPaid) {
		t.Errorf("tax lines do not add up to the headline: %+v", tax)
	}
	// 1000 invoiced less the 100 credited; the voided invoice is left out.
	if tax.SalesInvoiceCount != 1 || !near(tax.TaxableSales, 900) || tax.CreditNoteCount != 1 {
		t.Errorf("invoices = %d sales (taxable %v, want 900), %d credit notes; want the voided one left out", tax.SalesInvoiceCount, tax.TaxableSales, tax.CreditNoteCount)
	}
}
