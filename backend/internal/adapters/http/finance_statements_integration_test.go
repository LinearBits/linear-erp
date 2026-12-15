//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	reportsservice "github.com/LinearBits/linear-erp/internal/modules/reports/service"
	reportstypes "github.com/LinearBits/linear-erp/internal/modules/reports/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestFinanceStatementsAgreeWithTheLedger posts a small month of business on
// a fresh company with the standard chart (owner capital, a sales invoice and
// part payment, a supplier bill for services and its payment, an approved and
// reimbursed expense claim, a payroll accrual through the posting port, and a
// manual journal that is reversed) and checks that the statements agree with
// each other and with the expected account balances: the trial balance
// balances, assets = liabilities + equity, the profit and loss equals the
// earnings the balance sheet carries, and AR/AP aging equals the AR/AP ledger.
func TestFinanceStatementsAgreeWithTheLedger(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	// The app's session defaults: invoices dated today are today's in UTC.
	db, ctx, cancel := openAppSessionFlowDB(t)
	defer cancel()

	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Statements Tenant", "Statements Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"transaction_ledgers", "journals", "payments", "invoices", "expenses", "customers", "vendors", "chart_of_accounts", "outbox_events", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	// The finance module's own ledger lookup, not the CRUD stand-in the shared
	// integration registry carries.
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	post := financemodule.NewFinancePostPort(fin, crudPort)
	deps.Registry.Register(plugincaps.CapFinancePost, post)
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(fin, financeRepo, crudPort, nil))
	reports := reportsservice.NewService(deps)

	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-accountant", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	create := func(entity string, row map[string]any) string {
		t.Helper()
		id := uuid.NewString()
		row["id"], row["tenant_id"], row["company_id"] = id, tenantID, companyID
		_, err := crudPort.Create(actx, entity, row)
		must("create "+entity, err)
		return id
	}
	today := time.Now().UTC().Format("2006-01-02")

	seeded, err := fin.SeedChartOfAccounts(actx, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	if again, err := fin.SeedChartOfAccounts(actx, financetypes.SeedChartOfAccountsRequest{}); err != nil || again.Created != 0 || again.Skipped != seeded.Created {
		t.Fatalf("second load of the standard chart = %+v, %v; want nothing added", again, err)
	}

	// Owner puts 10,000 in the bank (manual journal by account code).
	code := func(c string) string {
		t.Helper()
		var id string
		must("account "+c, db.QueryRow(ctx, `SELECT id FROM chart_of_accounts WHERE tenant_id = $1 AND company_id = $2 AND account_code LIKE '%' || $3`,
			tenantID, companyID, c).Scan(&id))
		return id
	}
	// A manual journal is saved as a draft and posted by postJournal.
	journal := func(lines string) string {
		t.Helper()
		var entries []any
		must("journal lines", json.Unmarshal([]byte(lines), &entries))
		draft, err := fin.Journals().Create(actx, map[string]any{
			"journal_date": today, "entries": entries, "description": "manual", "journal_type": "general",
		})
		must("draft journal", err)
		res, err := fin.PostJournal(actx, financetypes.PostJournalRequest{JournalID: crud.Stringify(draft["id"])})
		must("post journal", err)
		return res.JournalID
	}
	journal(`[{"account_id":"` + code("1010") + `","debit":10000},{"account_id":"` + code("3000") + `","credit":10000}]`)

	customerID := create("Customer", map[string]any{"full_name": "Statements Customer"})
	supplierID := create("Vendor", map[string]any{"name": "Statements Supplier"})

	// Sales invoice 1,150 (1,000 + 150 tax), 500 collected by bank transfer.
	invoiceID := create("Invoice", map[string]any{
		"invoice_number": "INV-ST-1", "invoice_type": "sales", "status": "sent", "customer_id": customerID,
		"currency": "USD", "invoice_date": today, "total": 1150.0, "tax": 150.0, "subtotal": 1000.0, "amount_paid": 0.0, "balance_due": 1150.0,
	})
	_, err = fin.ProcessInvoiceAccounting(actx, financetypes.ProcessInvoiceAccountingRequest{InvoiceID: invoiceID})
	must("post invoice", err)
	receiptID := create("Payment", map[string]any{
		"payment_number": "PAY-ST-1", "payment_type": "receipt", "status": "completed", "direction": "in", "payment_method": "bank_transfer",
		"amount": 500.0, "currency": "USD", "paid_at": time.Now().UTC(), "reference_type": "invoice", "reference_id": invoiceID,
		"customer_id": customerID,
	})
	_, err = fin.ProcessPaymentAccounting(actx, financetypes.ProcessPaymentAccountingRequest{PaymentID: receiptID})
	must("post receipt", err)
	// A retry posts nothing twice.
	_, err = fin.ProcessPaymentAccounting(actx, financetypes.ProcessPaymentAccountingRequest{PaymentID: receiptID})
	must("retry receipt", err)

	// Supplier bill for services 220 (200 + 20 input tax), paid in full.
	billID := create("Invoice", map[string]any{
		"invoice_number": "BILL-ST-1", "invoice_type": "purchase", "status": "sent", "supplier_id": supplierID,
		"currency": "USD", "invoice_date": today, "total": 220.0, "tax": 20.0, "subtotal": 200.0, "amount_paid": 0.0, "balance_due": 220.0,
	})
	_, err = fin.ProcessInvoiceAccounting(actx, financetypes.ProcessInvoiceAccountingRequest{InvoiceID: billID})
	must("post bill", err)
	billPaymentID := create("Payment", map[string]any{
		"payment_number": "PAY-ST-2", "payment_type": "disbursement", "status": "completed", "direction": "out", "payment_method": "bank_transfer",
		"amount": 220.0, "currency": "USD", "paid_at": time.Now().UTC(), "reference_type": "invoice", "reference_id": billID,
		"supplier_id": supplierID,
	})
	_, err = fin.ProcessPaymentAccounting(actx, financetypes.ProcessPaymentAccountingRequest{PaymentID: billPaymentID})
	must("post bill payment", err)

	// Expense claim 80 by another employee: approved (accrued), then reimbursed.
	expenseID := create("Expense", map[string]any{
		"category": "Travel", "description": "Taxi", "amount": 80.0, "status": "pending", "expense_date": today,
		"paid_by": uuid.NewString(), "created_by_id": "it-employee",
	})
	_, err = fin.ApproveExpense(actx, financetypes.ApproveExpenseRequest{ExpenseID: expenseID})
	must("approve expense", err)
	_, err = fin.ReimburseExpense(actx, financetypes.ReimburseExpenseRequest{ExpenseID: expenseID})
	must("reimburse expense", err)

	// Payroll accrual through the posting port, with the symbols payroll uses.
	accrual, err := post.PostJournalEntry(actx, plugincaps.JournalEntryRequest{
		CompanyID: companyID, Date: time.Now().UTC(), Description: "Payroll", DedupeKey: "payroll-accrual:" + companyID,
		Lines: []plugincaps.JournalLine{
			{AccountID: "payroll_expense", Debit: 1000},
			{AccountID: "payroll_tax_payable", Credit: 100},
			{AccountID: "payroll_payable", Credit: 900},
		},
	})
	if err != nil || !accrual.Posted {
		t.Fatalf("payroll accrual on the standard chart = %+v, %v", accrual, err)
	}

	// A mistaken rent entry, reversed.
	rentID := journal(`[{"account_id":"` + code("6100") + `","debit":300},{"account_id":"` + code("1010") + `","credit":300}]`)
	_, err = fin.ReverseJournal(actx, financetypes.ReverseJournalRequest{JournalID: rentID, Reason: "wrong month"})
	must("reverse rent", err)

	// The database keeps the ledger balanced and posted lines final.
	var rentLine string
	must("rent line", db.QueryRow(ctx, `SELECT id FROM transaction_ledgers WHERE journal_id = $1 AND debit > 0`, rentID).Scan(&rentLine))
	if _, err := db.Exec(ctx, `UPDATE transaction_ledgers SET debit = 301 WHERE id = $1`, rentLine); err == nil {
		t.Fatal("a posted journal's line was edited in the database")
	}
	if _, err := db.Exec(ctx, `DELETE FROM transaction_ledgers WHERE id = $1`, rentLine); err == nil {
		t.Fatal("a posted journal's line was deleted in the database")
	}
	tx, err := db.Begin(ctx)
	must("begin", err)
	_, err = tx.Exec(ctx, `INSERT INTO journals (id, tenant_id, company_id, status) VALUES ('it-unbalanced', $1, $2, 'posted')`, tenantID, companyID)
	must("insert header", err)
	_, err = tx.Exec(ctx, `INSERT INTO transaction_ledgers (id, tenant_id, company_id, journal_id, account_id, debit, credit, raw_payload)
		VALUES ('it-unbalanced-1', $1, $2, 'it-unbalanced', $3, 10, 0, '{}')`, tenantID, companyID, code("1010"))
	must("insert line", err)
	if err := tx.Commit(ctx); err == nil {
		t.Fatal("an unbalanced posted journal was committed")
	}

	// Every posting is a balanced journal.
	var unbalanced int
	must("journal balance", db.QueryRow(ctx, `SELECT count(*) FROM (
		SELECT tl.journal_id FROM transaction_ledgers tl WHERE tl.tenant_id = $1 GROUP BY tl.journal_id
		HAVING abs(sum(tl.debit) - sum(tl.credit)) > 0.004) x`, tenantID).Scan(&unbalanced))
	if unbalanced != 0 {
		t.Fatalf("%d journals do not balance", unbalanced)
	}

	balances, err := financeRepo.GetAccountBalancesByLedger(actx, tenantID, companyID)
	must("ledger balances", err)
	want := map[string]float64{
		"1010": 10000 + 500 - 220 - 80, // bank
		"1100": 1150 - 500,             // AR
		"1250": 20,                     // input tax
		"2000": 0,                      // AP (bill paid)
		"2110": -900,                   // salaries payable
		"2120": -100,                   // payroll tax payable
		"2170": 0,                      // employee reimbursements (paid)
		"2200": -150,                   // sales tax payable
		"3000": -10000,                 // owner's equity
		"4000": -1000,                  // sales revenue
		"6000": 1000,                   // salaries
		"6100": 0,                      // rent (reversed)
		"6900": 200 + 80,               // general expenses: bill + expense claim
		"5000": 0,                      // nothing reaches cost of goods sold
	}
	for c, v := range want {
		if got := balances[code(c)]; math.Abs(got-v) > 0.005 {
			t.Errorf("account %s balance = %.2f, want %.2f", c, got, v)
		}
	}

	req := reportstypes.ReportRequest{TenantID: tenantID, CompanyID: companyID}
	tb, err := reports.GetTrialBalance(actx, req)
	must("trial balance", err)
	if math.Abs(tb.TotalDebit-tb.TotalCredit) > 0.005 {
		t.Fatalf("trial balance debit %.2f != credit %.2f", tb.TotalDebit, tb.TotalCredit)
	}
	pl, err := reports.GetProfitLoss(actx, req)
	must("profit and loss", err)
	if math.Abs(pl.TotalRevenue-1000) > 0.005 || math.Abs(pl.TotalExpenses-1280) > 0.005 || math.Abs(pl.NetProfit+280) > 0.005 {
		t.Fatalf("P&L = %+v; want revenue 1000, expenses 1280, net -280", pl)
	}
	bs, err := reports.GetBalanceSheet(actx, req)
	must("balance sheet", err)
	if !bs.IsBalanced || math.Abs(bs.TotalAssets-bs.TotalLiabilitiesAndEquity) > 0.005 || len(bs.Unclassified) != 0 {
		t.Fatalf("balance sheet does not balance: %+v", bs)
	}
	earnings := bs.Equity.CurrentYearProfit + bs.Equity.RetainedEarnings
	if math.Abs(bs.TotalAssets-(10200+650+20)) > 0.005 || math.Abs(earnings-pl.NetProfit) > 0.005 {
		t.Fatalf("balance sheet = %+v; want assets 10870 and earnings equal to the P&L net %.2f", bs, pl.NetProfit)
	}
	cf, err := reports.GetCashFlow(actx, req)
	must("cash flow", err)
	if math.Abs(cf.NetCashChange-10200) > 0.005 || math.Abs(cf.ClosingCash-10200) > 0.005 ||
		math.Abs(cf.Operating.Total+cf.Investing.Total+cf.Financing.Total-cf.NetCashChange) > 0.005 {
		t.Fatalf("cash flow = %+v; want the bank's 10200 movement from its sections", cf)
	}
	ar, err := reports.GetARAgingReport(actx, req)
	must("AR aging", err)
	if math.Abs(ar.TotalOutstanding-650) > 0.005 {
		t.Fatalf("AR aging outstanding = %.2f; want the AR ledger balance 650", ar.TotalOutstanding)
	}
	ap, err := reports.GetAPAgingReport(actx, req)
	must("AP aging", err)
	if math.Abs(ap.TotalOutstanding) > 0.005 {
		t.Fatalf("AP aging outstanding = %.2f; want 0 (the bill is paid)", ap.TotalOutstanding)
	}
	// The subledgers agree with their control accounts, and the customer's
	// balance is what they owe.
	rec, err := fin.GetSubledgerReconciliation(actx, financetypes.SubledgerReconciliationRequest{})
	must("subledger reconciliation", err)
	if !rec.Balanced || math.Abs(rec.Receivable.Subledger-650) > 0.005 || math.Abs(rec.Receivable.Ledger-650) > 0.005 || math.Abs(rec.Payable.Ledger) > 0.005 {
		t.Fatalf("subledger reconciliation = %+v; want AR 650 on both sides and nothing payable", rec)
	}
	var owed float64
	must("customer balance", db.QueryRow(ctx, `SELECT account_balance FROM customers WHERE id = $1`, customerID).Scan(&owed))
	if math.Abs(owed-650) > 0.005 {
		t.Fatalf("customer account_balance = %.2f, want 650", owed)
	}

	// The cash forecast opens with the cash the statements close with and
	// counts on exactly what the aging says is owed, each way.
	forecast, err := reports.GetCashForecast(actx, reportsservice.CashForecastRequest{})
	must("cash forecast", err)
	var receipts, payments float64
	for _, week := range forecast.Weeks {
		receipts += week.Receipts
		payments += week.Payments
	}
	if len(forecast.Weeks) != 13 || math.Abs(forecast.OpeningCash-cf.ClosingCash) > 0.005 ||
		math.Abs(receipts+forecast.LaterReceipts-ar.TotalOutstanding) > 0.005 ||
		math.Abs(payments+forecast.LaterPayments-ap.TotalOutstanding) > 0.005 ||
		math.Abs(forecast.ClosingCash-(cf.ClosingCash+receipts-payments)) > 0.005 {
		t.Fatalf("cash forecast = opening %.2f, receipts %.2f (+%.2f later), payments %.2f (+%.2f later), closing %.2f; want cash %.2f, receivables %.2f, payables %.2f",
			forecast.OpeningCash, receipts, forecast.LaterReceipts, payments, forecast.LaterPayments, forecast.ClosingCash,
			cf.ClosingCash, ar.TotalOutstanding, ap.TotalOutstanding)
	}
	if len(forecast.Largest) != 1 || forecast.Largest[0].Side != "receipt" || forecast.Largest[0].Number != "INV-ST-1" ||
		forecast.Largest[0].PartyID != customerID || math.Abs(forecast.Largest[0].Amount-650) > 0.005 {
		t.Fatalf("largest expected cash = %+v; want the 650 still owed on INV-ST-1", forecast.Largest)
	}
	// The collections worklist reads the same receivables: all of the 650 is
	// owed by one customer, and none of it is past due yet.
	worklist, err := reports.GetCollectionsWorklist(actx, reportsservice.CollectionsRequest{})
	must("collections worklist", err)
	if math.Abs(worklist.Summary.Outstanding-ar.TotalOutstanding) > 0.005 || worklist.Summary.Accounts != 1 ||
		worklist.Summary.Overdue != 0 || len(worklist.Accounts) != 0 {
		t.Fatalf("collections = %+v; want one account owing %.2f, nothing past due", worklist, ar.TotalOutstanding)
	}

	// Counting on none of what is overdue, and everyone a month late, never
	// counts on more.
	none := 0.0
	cautious, err := reports.GetCashForecast(actx, reportsservice.CashForecastRequest{Weeks: 4, CollectionSlipDays: 30, OverdueCollectionPercent: &none})
	must("cautious cash forecast", err)
	if len(cautious.Weeks) != 4 || cautious.ClosingCash > forecast.ClosingCash+0.005 || math.Abs(cautious.OpeningCash-forecast.OpeningCash) > 0.005 {
		t.Fatalf("cautious forecast closes at %.2f over %d weeks; want no more than %.2f over 4", cautious.ClosingCash, len(cautious.Weeks), forecast.ClosingCash)
	}
}
