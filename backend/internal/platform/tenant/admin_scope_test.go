package tenant

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
)

// BWC-003: platform admin billing reads without tenant require break-glass (fail closed otherwise).
func TestRequireAdminTenantScope_BillingEntityFailsClosedWithoutTenant(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{
		UserID: "ops-1",
		Role:   "platform_admin",
	})
	if err := RequireAdminTenantScope(ctx, "TenantModule", false); err == nil {
		t.Fatal("expected platform admin without tenant to be rejected for tenant-scoped billing module entity")
	}
}

func TestRequireAdminTenantScope_BreakGlassAllowsUnscopedBillingRead(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{
		UserID: "ops-1",
		Role:   "platform_admin",
	})
	ctx = breakglass.WithContext(ctx, true, "billing incident review")
	if err := RequireAdminTenantScope(ctx, "TenantModule", false); err != nil {
		t.Fatalf("expected break-glass read without tenant to pass, got %v", err)
	}
}

// A self-signup setup_admin must not use break-glass to clear the tenant-scope
// gate: break-glass is a platform-operator tool, not an onboarding one.
func TestRequireAdminTenantScope_BreakGlassDoesNotHelpSetupAdmin(t *testing.T) {
	ctx := breakglass.WithContext(
		WithScope(context.Background(), Scope{UserID: "setup-1", Role: "setup_admin"}),
		true,
		"setup admin break-glass read attempt",
	)
	if err := RequireAdminTenantScope(ctx, "TenantModule", false); err == nil {
		t.Fatal("expected setup_admin break-glass read without tenant to be rejected")
	}
}

func TestRequireAdminTenantScope_BreakGlassBlocksUnscopedWrite(t *testing.T) {
	ctx := breakglass.WithContext(
		WithScope(context.Background(), Scope{UserID: "ops-1", Role: "platform_admin"}),
		true,
		"billing write attempt",
	)
	if err := RequireAdminTenantScope(ctx, "TenantModule", true); err == nil {
		t.Fatal("expected break-glass to block unscoped writes")
	}
}
