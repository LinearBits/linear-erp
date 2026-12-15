package service

import (
	"strings"
	"testing"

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
