package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A subscription's renewal invoice is issued past the customer's credit limit
// by the renewal job, which has no role; a direct invoice, or one naming a
// subscription that is cancelled or another customer's, is still checked.
func TestSubscriptionRenewalSkipsTheInvoiceCreditCheck(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	repo := svc.Repo()
	for entity, row := range map[string]map[string]any{
		"Customer": {"id": "cust-sub", "tenant_id": "tenant-1", "company_id": "company-1", "full_name": "Ada", "credit_limit": 100.0, "account_balance": 80.0},
		"SystemSetting": {"id": "s-cc", "tenant_id": "tenant-1", "company_id": "company-1", "category": "sales",
			"setting_key": "credit_check_invoices", "setting_value": "true"},
	} {
		if _, err := repo.Create(ctx, entity, row); err != nil {
			t.Fatal(err)
		}
	}
	for _, sub := range []map[string]any{
		{"id": "sub-active", "customer_id": "cust-sub", "status": "active"},
		{"id": "sub-overdue", "customer_id": "cust-sub", "status": "overdue"},
		{"id": "sub-cancelled", "customer_id": "cust-sub", "status": "cancelled"},
		{"id": "sub-other", "customer_id": "cust-other", "status": "active"},
	} {
		sub["tenant_id"], sub["company_id"] = "tenant-1", "company-1"
		if _, err := repo.Create(ctx, "CustomerSubscription", sub); err != nil {
			t.Fatal(err)
		}
	}
	job := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	invoice := func(subscriptionID string) map[string]any {
		return map[string]any{"invoice_type": "sales", "customer_id": "cust-sub", "company_id": "company-1", "total": 50.0, "subscription_id": subscriptionID}
	}
	for _, id := range []string{"sub-active", "sub-overdue"} {
		if err := svc.checkSalesInvoiceCredit(job, invoice(id), invoicekind.Sales); err != nil {
			t.Fatalf("renewal of %s: %v", id, err)
		}
		if svc.invoiceCreditLimitEnforced(job, invoice(id)) {
			t.Fatalf("renewal of %s: the balance refresh must not refuse it", id)
		}
	}
	// A person naming the subscription on an invoice they write is checked.
	clerk := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", UserID: "user-1", Role: "sales_rep"})
	if err := svc.checkSalesInvoiceCredit(clerk, invoice("sub-active"), invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "needs a supervisor") {
		t.Fatalf("user invoice naming an active subscription: err %v, want the credit check", err)
	}
	if !svc.invoiceCreditLimitEnforced(clerk, invoice("sub-active")) {
		t.Fatal("user invoice naming an active subscription: the balance refresh must enforce the limit")
	}
	for _, id := range []string{"", "sub-cancelled", "sub-other", "sub-missing"} {
		if err := svc.checkSalesInvoiceCredit(job, invoice(id), invoicekind.Sales); err == nil || !strings.Contains(err.Error(), "needs a supervisor") {
			t.Fatalf("invoice naming %q: err %v, want the credit check", id, err)
		}
		if !svc.invoiceCreditLimitEnforced(job, invoice(id)) {
			t.Fatalf("invoice naming %q: the balance refresh must enforce the limit", id)
		}
	}
}

// The renewal job dates an invoice due on the day it issues it. A
// finance.payment_terms rule of the company's own gives it longer, except for a
// customer with terms of their own, where the rule is asked about no invoice.
func TestSubscriptionRenewalTakesTheCompanysTerms(t *testing.T) {
	svc, ctx := newInvoicePricingService(t)
	for _, id := range []string{"customer-1", "cust-own"} {
		if _, err := svc.Repo().Create(ctx, "CustomerSubscription", map[string]any{
			"id": "sub-" + id, "tenant_id": "tenant-1", "company_id": "company-1", "customer_id": id, "status": "active",
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Repo().Create(ctx, "Customer", map[string]any{"id": "cust-own", "tenant_id": "tenant-1", "company_id": "company-1", "payment_terms": "net_60"}); err != nil {
		t.Fatal(err)
	}
	job := tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1"})
	issued := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	due := func(ctx context.Context, customer string) (terms any, day string) {
		t.Helper()
		doc := map[string]any{"invoice_type": "sales", "customer_id": customer, "subscription_id": "sub-" + customer, "invoice_date": issued, "due_at": issued, "total": 10.0}
		if err := svc.applySalesInvoiceTerms(ctx, doc, invoicekind.Sales); err != nil {
			t.Fatal(err)
		}
		if err := setInvoiceDates(doc, issued); err != nil {
			t.Fatal(err)
		}
		return doc["payment_terms"], parseJournalDate(doc["due_at"]).Format(time.DateOnly)
	}
	net15 := func(map[string]any) map[string]any {
		return map[string]any{"due_days": 15.0, "payment_terms_label": "Net 15"}
	}
	for name, tc := range map[string]struct {
		rule     func(map[string]any) map[string]any
		ctx      context.Context
		customer string
		terms    any
		day      string
	}{
		"no rule of the company's own": {nil, job, "customer-1", nil, "2026-12-01"},
		"the rule answers":             {net15, job, "customer-1", "net_15", "2026-12-16"},
		"the rule gives no answer":     {func(map[string]any) map[string]any { return nil }, job, "customer-1", nil, "2026-12-01"},
		"terms of the customer's own":  {net15, job, "cust-own", nil, "2026-12-01"},
		"a day a person gave":          {net15, invoiceStaff(ctx, "sales_rep"), "customer-1", nil, "2026-12-01"},
	} {
		t.Run(name, func(t *testing.T) {
			useCompanyRules(t, map[string]func(map[string]any) map[string]any{"finance.payment_terms": tc.rule})
			if terms, day := due(tc.ctx, tc.customer); terms != tc.terms || day != tc.day {
				t.Errorf("terms %v, due %s; want %v, %s", terms, day, tc.terms, tc.day)
			}
		})
	}
}
