package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubTaxAuth struct {
	plugincaps.AuthorizationPort
	allow bool
}

func (s stubTaxAuth) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if s.allow && req.Resource == "pos" && (req.Action == "approve" || req.Action == "admin") {
		return plugincaps.AuthorizeResult{Allowed: true}
	}
	return plugincaps.AuthorizeResult{Allowed: false}
}

func (s stubTaxAuth) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{MaxDiscountPercent: 100}, nil
}

func (s stubTaxAuth) UserRoleLimits(context.Context, plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{MaxDiscountPercent: 100}, nil
}

func TestReconcileSaleTotals_CustomItemsTaxableAndExempt(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{10}, companyPricing("USD", false))
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "cashier-1", Role: "cashier"})

	taxable := true
	exempt := false
	p := reconcileParams(nil, 0, 0, nil)
	p.Items = []types.ProcessSaleItem{
		{
			IsCustom:    true,
			ProductName: "Express tailoring",
			Quantity:    2,
			UnitPrice:   decimal.NewFromInt(25),
			Taxable:     &taxable,
		},
		{
			IsCustom:    true,
			ProductName: "Charity donation",
			Quantity:    1,
			UnitPrice:   decimal.NewFromInt(10),
			Taxable:     &exempt,
		},
	}
	p.Subtotal = decimal.NewFromInt(60)
	p.Tax = decimal.NewFromInt(5)
	p.Total = decimal.NewFromInt(65)

	out, err := svc.reconcileSaleTotals(ctx, repo, p)
	if err != nil {
		t.Fatalf("reconcile custom items: %v", err)
	}
	if !out.Subtotal.Equal(decimal.NewFromInt(60)) {
		t.Fatalf("subtotal = %v, want 60", out.Subtotal)
	}
	if !out.Tax.Equal(decimal.NewFromInt(5)) {
		t.Fatalf("tax = %v, want 5 (10%% of 50 only)", out.Tax)
	}
	if !out.Total.Equal(decimal.NewFromInt(65)) {
		t.Fatalf("total = %v, want 65", out.Total)
	}
	if out.SaleItems[0].ItemName != "Express tailoring" || out.SaleItems[1].ItemName != "Charity donation" {
		t.Fatalf("custom item names overwritten: %q, %q", out.SaleItems[0].ItemName, out.SaleItems[1].ItemName)
	}
	if out.Items[0].ProductName != "Express tailoring" || out.Items[0].SKU != "" {
		t.Fatalf("persisted item[0] = %+v", out.Items[0])
	}
	if out.Items[0].ProductID == "" {
		t.Fatal("custom item should resolve backing system service product ID")
	}
}

func TestReconcileSaleTotals_CustomItemValidation(t *testing.T) {
	svc, ctx, repo := reconcileFixture(t, []float64{10}, companyPricing("USD", false))
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "cashier-1", Role: "cashier"})

	p := reconcileParams(nil, 0, 0, nil)
	p.Items = []types.ProcessSaleItem{{IsCustom: true, ProductName: "  ", Quantity: 1, UnitPrice: decimal.NewFromInt(10)}}
	p.Subtotal, p.Total = decimal.NewFromInt(10), decimal.NewFromInt(11)
	if _, err := svc.reconcileSaleTotals(ctx, repo, p); err == nil {
		t.Fatal("expected validation error for blank custom item description")
	}

	p.Items = []types.ProcessSaleItem{{IsCustom: true, ProductName: "Fee", Quantity: 1, UnitPrice: decimal.Zero}}
	p.Subtotal, p.Total = decimal.Zero, decimal.Zero
	if _, err := svc.reconcileSaleTotals(ctx, repo, p); err == nil {
		t.Fatal("expected validation error for zero custom item unit price")
	}
}

func TestReconcileSaleTotals_TaxExemptOverrideRequiresManagerPIN(t *testing.T) {
	approval.SetSigningSecret("test-secret-for-tax-exempt-override")
	t.Cleanup(func() { approval.SetSigningSecret("") })

	svc, ctx, repo := reconcileFixture(t, []float64{10}, companyPricing("USD", false))
	svc.auth = stubTaxAuth{allow: true}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "tenant-test", CompanyID: "company-test", UserID: "cashier-1", Role: "admin"})

	base := moneySaleParams(map[string]float64{"prod-a": 1}, []string{"prod-a"}, 100, 0, 0, 100)
	base.SessionID = "sess-42"
	base.TaxExemptOverride = true
	base.TaxExemptReason = "Diplomatic purchase"
	base.TaxExemptCertificate = "DIP-9001"

	// Without manager token, even an admin caller must be rejected with approval_required.
	if _, err := svc.reconcileSaleTotals(ctx, repo, base); err == nil {
		t.Fatal("tax-exempt override without manager approval token must fail")
	}

	// Blank reason is rejected even with a token.
	noReason := base
	noReason.TaxExemptReason = "  "
	if _, err := svc.reconcileSaleTotals(ctx, repo, noReason); err == nil {
		t.Fatal("tax-exempt override without reason must fail")
	}

	// Mint valid manager approval token bound to the session.
	tok, err := approval.Issue("mgr-1", "tenant-test", "company-test", approval.Binding{
		Action:     approval.ActionTaxExemptOverride,
		ResourceID: "sess-42",
	}, time.Now())
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	base.TaxExemptApprovalToken = tok

	out, err := svc.reconcileSaleTotals(ctx, repo, base)
	if err != nil {
		t.Fatalf("reconcile with valid manager approval: %v", err)
	}
	if !out.Tax.IsZero() || !out.Total.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("tax=%v total=%v, want 0 / 100", out.Tax, out.Total)
	}
	if out.TaxExemptRecord == nil || out.TaxExemptRecord.Reason != "Diplomatic purchase" || out.TaxExemptRecord.Certificate != "DIP-9001" || out.TaxExemptRecord.ApprovedBy != "mgr-1" {
		t.Fatalf("unexpected TaxExemptRecord: %+v", out.TaxExemptRecord)
	}

	// Token is single-use: replaying it must fail.
	if _, err := svc.reconcileSaleTotals(ctx, repo, base); err == nil {
		t.Fatal("replayed tax-exempt approval token must be rejected")
	}
}
