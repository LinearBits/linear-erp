//go:build integration

package http_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	financemodule "github.com/LinearBits/linear-erp/internal/modules/finance"
	finrepo "github.com/LinearBits/linear-erp/internal/modules/finance/repository"
	financeservice "github.com/LinearBits/linear-erp/internal/modules/finance/service"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestFinanceReceivablesReviewFixes runs, on the real ledger:
//   - a bounced receipt of a customer the credit limit blocks is voided (the
//     credit limit is checked when credit is given, not when a payment that
//     settled an invoice is undone);
//   - an invoice a live credit note credits cannot be cancelled under it, and
//     can once the note is cancelled;
//   - zero payments are refused;
//   - the receivables subledger agrees with its control account throughout.
func TestFinanceReceivablesReviewFixes(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Review Fixes Tenant", "Review Fixes Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"invoice_allocations", "transaction_ledgers", "journals", "payments", "invoices", "customers", "system_settings", "document_sequences", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs"} {
			_, _ = db.Exec(bg, `DELETE FROM `+table+` WHERE tenant_id = $1`, tenantID)
		}
		_, _ = db.Exec(bg, `DELETE FROM companies WHERE id = $1`, companyID)
		_, _ = db.Exec(bg, `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveIntegrationAuthPort{})
	reg.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(crudPort))
	reg.Register(plugincaps.CapTaxCalculation, integrationTaxPort(db))
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Config: testutil.Config(), Registry: reg, DB: db, EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db)})
	financeRepo := finrepo.NewRepository(db)
	fin := financeservice.NewService(deps, financeRepo)
	deps.Registry.Register(plugincaps.CapFinancePost, financemodule.NewFinancePostPort(fin, crudPort))
	registerIntegrationCorePorts(deps)
	deps.Registry.Register(plugincaps.CapFinanceLookup, financemodule.NewFinanceLookupPort(fin, financeRepo, crudPort, nil))

	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-accountant", Role: "tenant_admin"})
	must := func(step string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 0.005 }
	_, err := fin.SeedChartOfAccounts(actx, financetypes.SeedChartOfAccountsRequest{})
	must("seed chart", err)
	create := func(entity string, row map[string]any) string {
		t.Helper()
		id := uuid.NewString()
		row["id"], row["tenant_id"], row["company_id"] = id, tenantID, companyID
		_, err := crudPort.Create(actx, entity, row)
		must("create "+entity, err)
		return id
	}
	get := func(entity, id string) map[string]any {
		t.Helper()
		row, err := crudPort.Get(actx, entity, id)
		must("get "+entity, err)
		return row
	}
	reconciled := func(step string) {
		t.Helper()
		rec, err := fin.GetSubledgerReconciliation(actx, financetypes.SubledgerReconciliationRequest{})
		must("reconcile", err)
		if !rec.Balanced {
			t.Fatalf("%s: reconciliation = %+v", step, rec)
		}
	}
	issue := func(customerID, day string, price float64) (string, float64) {
		t.Helper()
		inv, err := fin.Invoices().Create(actx, map[string]any{
			"customer_id": customerID, "status": "sent", "invoice_date": day,
			"items": []any{map[string]any{"description": "Consulting", "quantity": 1, "unit_price": price}},
		})
		must("issue invoice", err)
		return crud.Stringify(inv["id"]), conv.ToFloat64(inv["total"])
	}
	receive := func(customerID, invoiceID string, amount float64, day string) string {
		t.Helper()
		pay, err := fin.Payments().Create(actx, map[string]any{
			"payment_type": "receipt", "customer_id": customerID, "status": "completed", "amount": amount,
			"payment_method": "bank_transfer", "paid_at": day + "T10:00:00Z",
			"reference_type": "invoice", "reference_id": invoiceID,
		})
		must("receive payment", err)
		return crud.Stringify(pay["id"])
	}

	// Zero is not a payment.
	plain := create("Customer", map[string]any{"full_name": "Plain Customer"})
	if _, err := fin.Payments().Create(actx, map[string]any{
		"payment_type": "receipt", "customer_id": plain, "status": "completed", "amount": 0,
		"payment_method": "cash", "paid_at": "2026-03-01T10:00:00Z",
	}); err == nil {
		t.Fatal("a zero receipt was recorded")
	}

	// The credit limit blocks credit beyond 1,000 for everyone.
	create("SystemSetting", map[string]any{"category": "sales", "setting_key": "credit_check_invoices", "setting_value": "true"})
	create("SystemSetting", map[string]any{"category": "sales", "setting_key": "credit_limit_action", "setting_value": `"block"`})
	limited := create("Customer", map[string]any{"full_name": "Limited Customer", "credit_limit": 1000.0})
	invA, totalA := issue(limited, "2026-03-02", 900)
	receipt := receive(limited, invA, totalA, "2026-03-03")
	_, totalB := issue(limited, "2026-03-04", 900)
	if _, err := fin.Invoices().Create(actx, map[string]any{
		"customer_id": limited, "status": "sent", "invoice_date": "2026-03-05",
		"items": []any{map[string]any{"description": "More", "quantity": 1, "unit_price": 900}},
	}); err == nil {
		t.Fatal("an invoice past the credit limit was issued")
	}
	reconciled("before the bounce")

	// The receipt bounces: voiding it puts invoice A back on the account past
	// the limit, which must not stop the void.
	_, err = fin.VoidPaymentAccounting(actx, financetypes.VoidPaymentAccountingRequest{PaymentID: receipt, Reason: "bounced"})
	must("void the bounced receipt", err)
	if due := conv.ToFloat64(get("Invoice", invA)["balance_due"]); !near(due, totalA) {
		t.Fatalf("invoice A due after the void = %v, want %v", due, totalA)
	}
	if balance := conv.ToFloat64(get("Customer", limited)["account_balance"]); !near(balance, totalA+totalB) {
		t.Fatalf("customer balance after the void = %v, want %v", balance, totalA+totalB)
	}
	reconciled("after the bounce")
	// Between the receipt and its bounce the ledger and the open items agree:
	// the void takes the receipt off both on the day it was voided.
	between, err := fin.GetSubledgerReconciliation(actx, financetypes.SubledgerReconciliationRequest{AsOf: "2026-03-20"})
	must("reconcile between the receipt and its bounce", err)
	if !between.Balanced {
		t.Fatalf("between the receipt and its bounce: reconciliation = %+v", between)
	}

	// A paid invoice is credited 30; the note stays open (nothing of this
	// customer is open to take it). The payment is then voided: the invoice
	// cannot be cancelled while the note credits it.
	other := create("Customer", map[string]any{"full_name": "Credited Customer"})
	invC, totalC := issue(other, "2026-03-06", 100)
	payC := receive(other, invC, totalC, "2026-03-07")
	cn, err := fin.Invoices().Create(actx, map[string]any{
		"invoice_type": "credit_note", "customer_id": other, "credited_invoice_id": invC, "status": "sent", "invoice_date": "2026-03-08",
		"items": []any{map[string]any{"description": "Goodwill", "quantity": 1, "unit_price": 30}},
	})
	must("issue credit note", err)
	noteID := crud.Stringify(cn["id"])
	_, err = fin.VoidPaymentAccounting(actx, financetypes.VoidPaymentAccountingRequest{PaymentID: payC, Reason: "wrong customer"})
	must("void the invoice's payment", err)
	if _, err := fin.Invoices().Update(actx, invC, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("an invoice a live credit note credits was cancelled under it")
	}
	if got := strings.ToLower(crud.Stringify(get("Invoice", invC)["status"])); got == "cancelled" {
		t.Fatalf("invoice C status = %s", got)
	}
	reconciled("credited invoice kept")

	_, err = fin.Invoices().Update(actx, noteID, map[string]any{"status": "cancelled"})
	must("cancel the credit note", err)
	_, err = fin.Invoices().Update(actx, invC, map[string]any{"status": "cancelled"})
	must("cancel the invoice once the note is gone", err)
	reconciled("both cancelled")

	// A euro invoice settled by three part receipts on account at its own
	// rate, each applied as it posts: every part rounds to the cent on its
	// own, yet together they must relieve exactly what the invoice put on
	// the receivable.
	_, err = db.Exec(ctx, `INSERT INTO exchange_rates (id, tenant_id, company_id, from_currency, to_currency, rate, effective_date) VALUES ($1,$2,$3,'EUR','USD',1.335,'2026-03-01')`, uuid.NewString(), tenantID, companyID)
	must("seed the euro rate", err)
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM exchange_rates WHERE tenant_id = $1`, tenantID)
	})
	euro := create("Customer", map[string]any{"full_name": "Euro Customer"})
	eur, err := fin.Invoices().Create(actx, map[string]any{
		"customer_id": euro, "status": "sent", "invoice_date": "2026-03-10", "currency": "EUR",
		"items": []any{map[string]any{"description": "Consulting", "quantity": 1, "unit_price": 100}},
	})
	must("issue the euro invoice", err)
	eurID, eurTotal := crud.Stringify(eur["id"]), conv.ToFloat64(eur["total"])
	part := math.Floor(eurTotal/3*100) / 100
	for i, amount := range []float64{part, part, math.Round((eurTotal-2*part)*100) / 100} {
		_, err := fin.Payments().Create(actx, map[string]any{
			"payment_type": "receipt", "customer_id": euro, "status": "completed", "amount": amount, "currency": "EUR",
			"payment_method": "bank_transfer", "paid_at": "2026-03-1" + string(rune('1'+i)) + "T10:00:00Z",
		})
		must("receive a euro part", err)
	}
	if due := conv.ToFloat64(get("Invoice", eurID)["balance_due"]); !near(due, 0) {
		t.Fatalf("euro invoice due = %v, want 0", due)
	}
	var receivable float64
	must("euro receivable", db.QueryRow(ctx, `SELECT COALESCE(SUM(debit - credit), 0)::float8 FROM transaction_ledgers
		WHERE tenant_id = $1 AND customer_id = $2 AND status = 'posted' AND account_id IN (
			SELECT account_id FROM posting_accounts WHERE tenant_id = $1 AND symbol = 'accounts_receivable')`, tenantID, euro).Scan(&receivable))
	if !near(receivable, 0) {
		t.Fatalf("a settled euro invoice leaves %v on the receivable", receivable)
	}
	reconciled("euro invoice settled in parts")
}

// TestPettyCashExpenseCancelIntegration: an expense paid out of an open till
// drawer is cancelled on the real ledger: its journal nets to nothing and
// the cash goes back into the same drawer as a pay-in.
func TestPettyCashExpenseCancelIntegration(t *testing.T) {
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()
	tenantID, companyID := ensureFlowIntegrationFixtures(ctx, t, db)
	seedSaleJournalChart(ctx, t, db, tenantID, companyID, []saleJournalAccount{
		{"1000", "Cash on Hand", "asset", "cash"},
		{"6100", "General Expenses", "expense", "general_expense"},
	})
	testutil.SeedMinimalSaleFixtures(ctx, t, db, tenantID, companyID)
	cashierID := uuid.NewString()
	if _, err := db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name) VALUES ($1, $2, $3, 'Petty', 'Cashier')`, cashierID, tenantID, companyID); err != nil {
		t.Fatalf("seed cashier: %v", err)
	}
	registerID, sessionID := seedCashierRegisterSession(ctx, t, db, tenantID, companyID, cashierID)

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(db))
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{Config: testutil.Config(), EventBus: events.NewBus(), TxMgr: typedrepo.NewTxManager(db), DB: db})
	drawer := &returnCashOps{}
	deps.Registry.Register(plugincaps.CapPOSSessionOps, drawer)
	registerIntegrationCorePorts(deps)
	fin := financeservice.NewService(deps, finrepo.NewRepository(db))
	actx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-manager", Role: "tenant_admin"})

	out, err := fin.RecordPettyCashExpense(actx, financetypes.RecordPettyCashExpenseRequest{
		SessionID: sessionID, Amount: 7.25, Description: "Cleaning supplies", IdempotencyKey: uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("pay out petty cash: %v", err)
	}
	expenseID := crud.Stringify(out["expense"].(map[string]any)["id"])
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.Exec(bg, `DELETE FROM transaction_ledgers WHERE journal_id IN (SELECT id FROM journals WHERE reference_id = $1)`, expenseID)
		_, _ = db.Exec(bg, `DELETE FROM journals WHERE reference_id = $1`, expenseID)
		_, _ = db.Exec(bg, `DELETE FROM expenses WHERE id = $1`, expenseID)
	})
	net := func() (cash, expense float64) {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT a.account_code, COALESCE(SUM(l.debit - l.credit), 0)::float8
			FROM journals j JOIN transaction_ledgers l ON l.journal_id = j.id AND l.deleted_at IS NULL
			JOIN chart_of_accounts a ON a.id = l.account_id
			WHERE j.tenant_id = $1 AND j.reference_type = 'expense' AND j.reference_id = $2
			GROUP BY a.account_code`, tenantID, expenseID)
		if err != nil {
			t.Fatalf("expense journals: %v", err)
		}
		defer rows.Close()
		for rows.Next() {
			var code string
			var v float64
			if err := rows.Scan(&code, &v); err != nil {
				t.Fatal(err)
			}
			switch code {
			case "1000":
				cash += v
			case "6100":
				expense += v
			}
		}
		return cash, expense
	}
	if cash, expense := net(); math.Abs(cash+7.25) > 0.005 || math.Abs(expense-7.25) > 0.005 {
		t.Fatalf("payout journal: cash %v, expense %v; want Cr cash / Dr expense 7.25", cash, expense)
	}

	if _, err := fin.CancelExpense(actx, financetypes.CancelExpenseRequest{ExpenseID: expenseID}); err != nil {
		t.Fatalf("cancel the till-paid expense: %v", err)
	}
	if cash, expense := net(); math.Abs(cash) > 0.005 || math.Abs(expense) > 0.005 {
		t.Fatalf("after the cancel: cash %v, expense %v; want both back to zero", cash, expense)
	}
	if len(drawer.calls) != 2 || drawer.calls[1].Type != "pay_in" || drawer.calls[1].Amount != 7.25 ||
		drawer.calls[1].SessionID != sessionID || drawer.calls[1].RegisterID != registerID {
		t.Fatalf("drawer movements = %+v, want the payout then a 7.25 pay-in to the same drawer", drawer.calls)
	}
	var status string
	if err := db.QueryRow(ctx, `SELECT status FROM expenses WHERE id = $1`, expenseID).Scan(&status); err != nil || status != "cancelled" {
		t.Fatalf("expense status = %q, %v; want cancelled", status, err)
	}
}
