package service

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A direct sales invoice without terms or a due date used to fall due the day
// it was issued; it now follows the customer's terms, else the company's
// default, else Net 30, as invoices made from orders do.
func TestDirectSalesInvoiceTakesTheTermsPrecedence(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	line := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}}

	created, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line})
	if err != nil {
		t.Fatal(err)
	}
	if created["payment_terms"] != "net_30" {
		t.Fatalf("nothing set: terms = %v, want net_30", created["payment_terms"])
	}

	if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": "default_payment_terms", "setting_value": `"net_15"`}); err != nil {
		t.Fatal(err)
	}
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line})
	if err != nil || created["payment_terms"] != "net_15" {
		t.Fatalf("company default: terms = %v, %v", created["payment_terms"], err)
	}

	if _, err := repo.Create(ctx, "Customer", map[string]any{"id": "cust-own", "tenant_id": "tenant-1", "company_id": "company-1", "payment_terms": "net_60"}); err != nil {
		t.Fatal(err)
	}
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "cust-own", "items": line})
	if err != nil || created["payment_terms"] != "net_60" {
		t.Fatalf("customer terms: terms = %v, %v", created["payment_terms"], err)
	}

	// Terms given are kept, and must be terms an invoice can fall due by.
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "cust-own", "items": line, "payment_terms": "immediate"})
	if err != nil || created["payment_terms"] != "immediate" {
		t.Fatalf("given terms: terms = %v, %v", created["payment_terms"], err)
	}
	if _, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line, "payment_terms": "whenever"}); err == nil ||
		!strings.Contains(err.Error(), "payment_terms") {
		t.Fatalf("unknown terms: err = %v", err)
	}
}

func TestCreditNoteWindow(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC)
	if _, err := repo.Create(ctx, "Invoice", map[string]any{"id": "inv-old", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_date": "2026-08-01"}); err != nil {
		t.Fatal(err)
	}
	note := map[string]any{"credited_invoice_id": "inv-old"}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, now); err != nil {
		t.Fatalf("no window by default: %v", err)
	}
	if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": "credit_note_window_days", "setting_value": `30`}); err != nil {
		t.Fatal(err)
	}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, now); err == nil {
		t.Fatal("a credit note for a 70-day-old invoice passed a 30-day window")
	}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, time.Date(2026, 8, 20, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("within the window: %v", err)
	}
	// Supplier bills are not touched.
	bill := map[string]any{"invoice_type": "purchase"}
	if err := svc.applySalesInvoiceTerms(ctx, bill, invoicekind.Purchase); err != nil || bill["payment_terms"] != nil {
		t.Fatalf("bill: %v %v", bill, err)
	}
}

func TestCreditNoteWindowAlsoAppliesAtIssue(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	if _, err := svc.Repo().Create(ctx, "Invoice", map[string]any{
		"id": "original", "tenant_id": "tenant-1", "company_id": "company-1", "invoice_date": "2026-10-20",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Repo().Create(ctx, "SystemSetting", map[string]any{
		"id": "credit-window", "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales",
		"setting_key": "credit_note_window_days", "setting_value": `30`,
	}); err != nil {
		t.Fatal(err)
	}
	note := map[string]any{"credited_invoice_id": "original", "invoice_type": "credit_note", "invoice_number": "CN-1", "total": 5.0,
		"items": []map[string]any{{"description": "Correction", "quantity": 1.0, "unit_price": 5.0}}}
	if err := svc.checkCreditNoteWindow(ctx, "company-1", note, time.Date(2026, 11, 19, 23, 59, 0, 0, time.UTC)); err != nil {
		t.Fatalf("last calendar day of window: %v", err)
	}
	svc.deps.Clock = pluginkit.FixedClock{Fixed: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)}
	if err := svc.issueInvoice(ctx, note, invoicekind.SalesCredit); err == nil || !strings.Contains(err.Error(), "30 days") {
		t.Fatalf("issuing an expired draft credit note: %v", err)
	}
}

func TestForeignInvoiceCreditCheckUsesBaseCurrency(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	if _, err := repo.Create(ctx, "Customer", map[string]any{
		"id": "cust-fx", "tenant_id": "tenant-1", "company_id": "company-1", "credit_limit": 100.0, "account_balance": 80.0,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, "SystemSetting", map[string]any{
		"id": "credit-check", "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales",
		"setting_key": "credit_check_invoices", "setting_value": `true`,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Create(ctx, "ExchangeRate", map[string]any{
		"id": "rate-eur", "tenant_id": "tenant-1", "company_id": "company-1", "from_currency": "EUR",
		"to_currency": "USD", "rate": 1.2, "effective_date": "2026-11-30",
	}); err != nil {
		t.Fatal(err)
	}
	svc.financeRepo = &stubFinanceRepo{entityRepo: repo}
	invoice := map[string]any{"invoice_type": "sales", "customer_id": "cust-fx", "currency": "EUR", "invoice_date": "2026-12-01", "total": 18.0}
	if err := svc.checkSalesInvoiceCredit(ctx, invoice, invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "needs a supervisor") {
		t.Fatalf("invoice for EUR 18 would put the account over USD 100: %v", err)
	}
}

// Direct invoices skipped the credit limit; with the check on they follow the
// company's credit limit action.
func TestDirectSalesInvoiceCreditCheck(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	if _, err := repo.Create(ctx, "Customer", map[string]any{"id": "cust-cr", "tenant_id": "tenant-1", "company_id": "company-1", "full_name": "Ada", "credit_limit": 100.0, "account_balance": 80.0}); err != nil {
		t.Fatal(err)
	}
	over := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "total": 50.0}
	within := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "total": 20.0}
	fromOrder := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "total": 50.0, "sales_order_id": "so-1"}
	if err := svc.checkSalesInvoiceCredit(ctx, over, invoicekind.Sales); err != nil {
		t.Fatalf("check off by default: %v", err)
	}
	// The balance refresh after the save enforces the limit exactly when
	// this policy refuses: it used to refuse every over-limit invoice.
	row := map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "company_id": "company-1"}
	if svc.invoiceCreditLimitEnforced(ctx, row) {
		t.Fatal("check off: the refresh must not enforce the limit")
	}
	setting := func(id, key, value string) {
		if _, err := repo.Create(ctx, "SystemSetting", map[string]any{"id": id, "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales", "setting_key": key, "setting_value": value}); err != nil {
			t.Fatal(err)
		}
	}
	setting("s-cc", "credit_check_invoices", "true")
	clerk := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "u2", Role: "sales_rep"})
	super := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "u3", Role: "supervisor"})
	if err := svc.checkSalesInvoiceCredit(clerk, over, invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "needs a supervisor") {
		t.Fatalf("approval, sales rep: err = %v", err)
	}
	if err := svc.checkSalesInvoiceCredit(super, over, invoicekind.Sales); err != nil {
		t.Fatalf("approval, supervisor: %v", err)
	}
	if !svc.invoiceCreditLimitEnforced(clerk, row) || svc.invoiceCreditLimitEnforced(super, row) {
		t.Fatal("approval: enforced for a sales rep, not for the supervisor who may issue it")
	}
	if svc.invoiceCreditLimitEnforced(clerk, map[string]any{"invoice_type": "sales", "customer_id": "cust-cr", "company_id": "company-1", "sales_order_id": "so-1"}) {
		t.Fatal("an order's invoice was checked at confirmation")
	}
	if err := svc.checkSalesInvoiceCredit(clerk, within, invoicekind.Sales); err != nil {
		t.Fatalf("within the limit: %v", err)
	}
	if err := svc.checkSalesInvoiceCredit(clerk, fromOrder, invoicekind.Sales); err != nil {
		t.Fatalf("an order's invoice was checked at confirmation: %v", err)
	}
	setting("s-ca", "credit_limit_action", `"block"`)
	if err := svc.checkSalesInvoiceCredit(super, over, invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "cannot be issued") {
		t.Fatalf("block, supervisor: err = %v", err)
	}
	if !svc.invoiceCreditLimitEnforced(super, row) {
		t.Fatal("block: enforced for everyone")
	}
}

// companyTermsExecutor answers finance.payment_terms as a rule the company published.
type companyTermsExecutor struct{ days float64 }

func (e companyTermsExecutor) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != "finance.payment_terms" {
		return &runner.Result{}, nil
	}
	return &runner.Result{
		Output: map[string]any{"due_days": e.days, "payment_terms_label": "Net"},
		Trace:  map[string]any{"source": "company", "revision": 3},
	}, nil
}
func (companyTermsExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (companyTermsExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// The company's finance.payment_terms rule decides the terms of a customer
// without any, and the invoice stores that it did; a customer's own terms win.
func TestDirectSalesInvoiceTermsFromTheCompanyRule(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	runner.Register(companyTermsExecutor{days: 15})
	t.Cleanup(func() { runner.Register(nil) })
	line := []any{map[string]any{"product_id": "p1", "quantity": 1, "unit_price": 10}}

	created, err := svc.Invoices().Create(ctx, map[string]any{"customer_id": "customer-1", "items": line})
	if err != nil {
		t.Fatal(err)
	}
	if created["payment_terms"] != "net_15" {
		t.Fatalf("terms = %v, want the rule's net_15", created["payment_terms"])
	}
	want := []logicinvoke.Decision{{Key: "finance.payment_terms", Source: "company", Revision: 3, Outcome: "applied"}}
	if got := logicinvoke.DecisionsFromPayload(created["raw_payload"]); !reflect.DeepEqual(got, want) {
		t.Fatalf("decisions = %+v, want %+v", got, want)
	}

	if _, err := svc.Repo().Create(ctx, "Customer", map[string]any{"id": "cust-own", "tenant_id": "tenant-1", "company_id": "company-1", "payment_terms": "net_60"}); err != nil {
		t.Fatal(err)
	}
	created, err = svc.Invoices().Create(ctx, map[string]any{"customer_id": "cust-own", "items": line})
	if err != nil || created["payment_terms"] != "net_60" {
		t.Fatalf("customer terms: terms = %v, %v", created["payment_terms"], err)
	}
	if got := logicinvoke.DecisionsFromPayload(created["raw_payload"]); got != nil {
		t.Fatalf("decisions = %+v, want none when the customer's own terms apply", got)
	}
}
