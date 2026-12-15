//go:build integration

package http_test

import (
	"context"
	"math"
	"strings"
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
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestFinanceSubledger runs a customer and a supplier through the
// receivables and payables subledger: an invoice falls due by its terms, a
// payment on account is an open credit until it is applied, a credit note is
// applied to an invoice, a voided payment's application is undone, aging as
// of a past date shows what was open then, the party balances follow, and the
// subledgers agree with their control accounts throughout.
func TestFinanceSubledger(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	db, ctx, cancel := openFlowIntegrationDB(t)
	defer cancel()

	tenantID := uuid.NewString()
	companyID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Subledger Tenant", "Subledger Co")
	t.Cleanup(func() {
		bg := context.Background()
		for _, table := range []string{"invoice_allocations", "transaction_ledgers", "journals", "payments", "invoices", "customers", "vendors", "posting_accounts", "chart_of_accounts", "outbox_events", "audit_logs"} {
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
	reports := reportsservice.NewService(deps)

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
	customerID := create("Customer", map[string]any{"full_name": "Subledger Customer"})
	supplierID := create("Vendor", map[string]any{"name": "Subledger Supplier"})
	get := func(entity, id string) map[string]any {
		t.Helper()
		row, err := crudPort.Get(actx, entity, id)
		must("get "+entity, err)
		return row
	}
	customerBalance := func() float64 { return conv.ToFloat64(get("Customer", customerID)["account_balance"]) }
	aging := func(asOf string) float64 {
		t.Helper()
		r, err := reports.GetARAgingReport(actx, reportstypes.ReportRequest{TenantID: tenantID, CompanyID: companyID, DateTo: asOf})
		must("AR aging "+asOf, err)
		return r.TotalOutstanding
	}
	reconciled := func(step string, receivable, payable float64) {
		t.Helper()
		rec, err := fin.GetSubledgerReconciliation(actx, financetypes.SubledgerReconciliationRequest{})
		must("reconcile", err)
		if !rec.Balanced || !near(rec.Receivable.Subledger, receivable) || !near(rec.Payable.Subledger, payable) {
			t.Fatalf("%s: reconciliation = %+v, want receivable %v and payable %v on both sides", step, rec, receivable, payable)
		}
	}

	// An invoice issued on Jan 10 on Net 30 falls due on Feb 9.
	inv, err := fin.Invoices().Create(actx, map[string]any{
		"customer_id": customerID, "status": "sent", "invoice_date": "2026-01-10", "payment_terms": "Net 30",
		"items": []any{map[string]any{"description": "Consulting", "quantity": 1, "unit_price": 1000}},
	})
	must("issue invoice", err)
	invoiceID := crud.Stringify(inv["id"])
	total := conv.ToFloat64(inv["total"])
	if due, _ := conv.ParseDate(crud.Stringify(get("Invoice", invoiceID)["due_at"])); due.UTC().Format("2006-01-02") != "2026-02-09" {
		t.Fatalf("due_at = %v, want 2026-02-09", due)
	}
	if !near(customerBalance(), total) {
		t.Fatalf("customer balance = %v, want the invoice %v", customerBalance(), total)
	}
	reconciled("invoice issued", total, 0)

	// A receipt on Jan 20 that names no invoice settles the customer's open
	// invoices as it posts, oldest due first; only what is left over would stay
	// on the account as a credit.
	pay, err := fin.Payments().Create(actx, map[string]any{
		"payment_type": "receipt", "customer_id": customerID, "status": "completed", "amount": 300.0,
		"payment_method": "bank_transfer", "paid_at": "2026-01-20T10:00:00Z", "payment_number": "PAY-SL-1",
	})
	must("receive payment", err)
	paymentID := crud.Stringify(pay["id"])
	if !near(customerBalance(), total-300) || !near(conv.ToFloat64(get("Invoice", invoiceID)["balance_due"]), total-300) {
		t.Fatalf("after the receipt: balance %v, invoice due %v", customerBalance(), get("Invoice", invoiceID)["balance_due"])
	}
	reconciled("receipt applied", total-300, 0)
	// It went to the invoice in full: none of it is left to apply again.
	if _, err := fin.AllocatePayment(actx, financetypes.AllocatePaymentRequest{PaymentID: paymentID, InvoiceID: invoiceID, Amount: 1}); err == nil || !strings.Contains(err.Error(), "unapplied") {
		t.Fatalf("a payment applied in full was applied again: %v", err)
	}

	// A credit note issued Jan 28 settles the open invoice as it is issued,
	// and is then closed: it cannot be applied a second time.
	cn, err := fin.Invoices().Create(actx, map[string]any{
		"invoice_type": "credit_note", "customer_id": customerID, "status": "sent", "invoice_date": "2026-01-28",
		"items": []any{map[string]any{"description": "Goodwill discount", "quantity": 1, "unit_price": 100}},
	})
	must("issue credit note", err)
	creditNoteID := crud.Stringify(cn["id"])
	credit := conv.ToFloat64(cn["total"])
	if !near(customerBalance(), total-300-credit) {
		t.Fatalf("after the credit note: balance %v, want %v", customerBalance(), total-300-credit)
	}
	if _, err := fin.ApplyCreditNote(actx, financetypes.ApplyCreditNoteRequest{CreditNoteID: creditNoteID, InvoiceID: invoiceID, Date: "2026-01-30"}); err == nil || !strings.Contains(err.Error(), "cannot be applied") {
		t.Fatalf("a credit note applied in full was applied again: %v", err)
	}
	if !near(conv.ToFloat64(get("Invoice", invoiceID)["balance_due"]), total-300-credit) || !near(conv.ToFloat64(get("Invoice", creditNoteID)["balance_due"]), 0) {
		t.Fatalf("after applying the credit note: invoice due %v, credit note open %v",
			get("Invoice", invoiceID)["balance_due"], get("Invoice", creditNoteID)["balance_due"])
	}
	reconciled("credit note applied", total-300-credit, 0)

	// Voiding the payment undoes its application: the invoice owes it again.
	_, err = fin.VoidPaymentAccounting(actx, financetypes.VoidPaymentAccountingRequest{PaymentID: paymentID, Reason: "bounced"})
	must("void payment", err)
	if !near(conv.ToFloat64(get("Invoice", invoiceID)["balance_due"]), total-credit) || !near(customerBalance(), total-credit) {
		t.Fatalf("after the void: invoice due %v, balance %v, want %v", get("Invoice", invoiceID)["balance_due"], customerBalance(), total-credit)
	}
	reconciled("payment voided", total-credit, 0)

	// Aging as of past dates shows what was open then, whatever happened
	// since (the payment was still good on Jan 31).
	for _, c := range []struct {
		asOf string
		want float64
	}{
		{"2026-01-15", total},
		{"2026-01-22", total - 300},
		{"2026-01-29", total - 300 - credit},
		{"2026-01-31", total - 300 - credit},
	} {
		if got := aging(c.asOf); !near(got, c.want) {
			t.Errorf("AR aging as of %s = %v, want %v", c.asOf, got, c.want)
		}
	}
	if got := aging(""); !near(got, total-credit) {
		t.Errorf("AR aging today = %v, want %v", got, total-credit)
	}
	// The open items name the party: the invoice, less the applied credit
	// note, is all that is open; on Jan 22 it was open less the receipt, which
	// had gone to it in full and left no credit open.
	open, err := fin.GetOpenItems(actx, financetypes.GetOpenItemsRequest{Side: "receivable", PartyID: customerID})
	must("open items", err)
	if len(open.Items) != 1 || open.Items[0].ID != invoiceID || open.Items[0].PartyName != "Subledger Customer" ||
		open.Items[0].DueDate != "2026-02-09" || !near(open.Total, total-credit) {
		t.Fatalf("open items = %+v", open)
	}
	// Each item also says what is open in its own currency (here the base
	// currency): the amount an allocation is entered in.
	if open.Items[0].Currency == "" || !near(open.Items[0].ForeignAmount, open.Items[0].Amount) {
		t.Fatalf("open item currency = %q, amount in it = %v, base amount %v", open.Items[0].Currency, open.Items[0].ForeignAmount, open.Items[0].Amount)
	}
	then, err := fin.GetOpenItems(actx, financetypes.GetOpenItemsRequest{Side: "receivable", AsOf: "2026-01-22"})
	must("open items Jan 22", err)
	kinds := map[string]int{}
	for _, it := range then.Items {
		kinds[it.Kind]++
	}
	if kinds["invoice"] != 1 || kinds["payment"] != 0 || !near(then.Total, total-300) {
		t.Fatalf("open items on Jan 22 = %+v", then)
	}

	// A supplier bill and its payment move the supplier's balance.
	bill, err := fin.Invoices().Create(actx, map[string]any{
		"invoice_type": "purchase", "supplier_id": supplierID, "status": "sent", "invoice_date": time.Now().UTC().Format("2006-01-02"),
		"items": []any{map[string]any{"description": "Rent", "quantity": 1, "unit_price": 500}},
	})
	must("receive bill", err)
	billTotal := conv.ToFloat64(bill["total"])
	if got := conv.ToFloat64(get("Vendor", supplierID)["current_balance"]); !near(got, billTotal) {
		t.Fatalf("supplier balance = %v, want the bill %v", got, billTotal)
	}
	reconciled("bill", total-credit, billTotal)
	billPayment, err := fin.Payments().Create(actx, map[string]any{
		"payment_type": "disbursement", "supplier_id": supplierID, "status": "completed", "amount": billTotal,
		"payment_method": "bank_transfer", "paid_at": time.Now().UTC(), "payment_number": "PAY-SL-2",
		"reference_type": "invoice", "reference_id": crud.Stringify(bill["id"]),
	})
	must("pay bill", err)
	if got := conv.ToFloat64(get("Vendor", supplierID)["current_balance"]); !near(got, 0) || get("Invoice", crud.Stringify(bill["id"]))["status"] != "paid" {
		t.Fatalf("after paying the bill: supplier balance %v, bill %v", got, get("Invoice", crud.Stringify(bill["id"]))["status"])
	}
	reconciled("bill paid", total-credit, 0)

	// A supplier payment on account settles their open bills oldest first.
	bill2, err := fin.Invoices().Create(actx, map[string]any{
		"invoice_type": "purchase", "supplier_id": supplierID, "status": "sent", "invoice_date": time.Now().UTC().Format("2006-01-02"),
		"items": []any{map[string]any{"description": "Cleaning", "quantity": 1, "unit_price": 80}},
	})
	must("second bill", err)
	bill2Total := conv.ToFloat64(bill2["total"])
	// The first bill's payment went to that bill in full: none of it is left
	// for this one.
	if _, err := fin.AllocatePayment(actx, financetypes.AllocatePaymentRequest{
		PaymentID: crud.Stringify(billPayment["id"]), InvoiceID: crud.Stringify(bill2["id"]), Amount: 1,
	}); err == nil || !strings.Contains(err.Error(), "unapplied") {
		t.Fatalf("a payment applied in full was applied to another bill: %v", err)
	}
	onAccount, err := fin.Payments().Create(actx, map[string]any{
		"payment_type": "disbursement", "supplier_id": supplierID, "status": "completed", "amount": bill2Total + 20,
		"payment_method": "bank_transfer", "paid_at": time.Now().UTC(), "payment_number": "PAY-SL-3",
	})
	must("pay supplier on account", err)
	applied2, err := fin.ApplyPaymentToOpenInvoices(actx, financetypes.ApplyPaymentToOpenInvoicesRequest{PaymentID: crud.Stringify(onAccount["id"])})
	must("apply supplier payment", err)
	if len(applied2.Allocations) != 1 || !near(applied2.Allocations[0].Amount, bill2Total) || !near(applied2.Unapplied, 20) {
		t.Fatalf("supplier payment applied = %+v", applied2)
	}
	if got := conv.ToFloat64(get("Vendor", supplierID)["current_balance"]); !near(got, -20) {
		t.Fatalf("supplier balance = %v, want -20 (paid 20 ahead)", got)
	}
	reconciled("supplier paid ahead", total-credit, -20)

	// Cancelling the applied credit note gives the invoice its amount back and
	// leaves the note's own amounts adding up to its total.
	_, err = fin.Invoices().Update(actx, creditNoteID, map[string]any{"status": "cancelled"})
	must("cancel credit note", err)
	note := get("Invoice", creditNoteID)
	if note["status"] != "cancelled" || !near(conv.ToFloat64(note["amount_paid"]), 0) || !near(conv.ToFloat64(note["balance_due"]), credit) {
		t.Fatalf("cancelled credit note = status %v, paid %v, due %v", note["status"], note["amount_paid"], note["balance_due"])
	}
	if !near(conv.ToFloat64(get("Invoice", invoiceID)["balance_due"]), total) || !near(customerBalance(), total) {
		t.Fatalf("after cancelling the credit note: invoice due %v, balance %v, want %v", get("Invoice", invoiceID)["balance_due"], customerBalance(), total)
	}
	reconciled("credit note cancelled", total, -20)
}
