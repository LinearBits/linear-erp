package http

import (
	"log/slog"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func init() {
	// Register policies needed for scope tests that aren't globally injected during isolated test runs
	entitypolicy.Register("userrole", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: false,
		AllowedFilterFields: entitypolicy.MergeDefaultFilterFields(
			"auth_user_id", "user_id", "is_active", "role_id", "role_type", "role_name", "base_role_type",
		),
	})
	entitypolicy.Register("notification", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
		AllowedFilterFields: entitypolicy.MergeDefaultFilterFields(
			"auth_user_id", "user_id", "is_read", "priority",
		),
	})
	entitypolicy.Register("module", entitypolicy.Behavior{
		Global: true,
		AllowedFilterFields: entitypolicy.MergeDefaultFilterFields(
			"code", "is_active", "is_core",
		),
		AllowedSortFields: entitypolicy.MergeDefaultSortFields("display_order"),
	})
	entitypolicy.Register("companysettings", entitypolicy.Behavior{
		TenantScoped:        true,
		CompanyScoped:       true,
		AllowedFilterFields: entitypolicy.MergeDefaultFilterFields("key"),
	})
	entitypolicy.Register("Company", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: false,
	})
	entitypolicy.Register("product", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
	})
	entitypolicy.Register("sale", entitypolicy.Behavior{
		TenantScoped:  true,
		CompanyScoped: true,
	})
}

func TestValidateReadScope_PlatformAdminCanReadWithoutCompanyScope(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		TenantID: "ten-1",
		Role:     "platform_admin",
	})

	if err := validateEntityReadScope(ctx, "product"); err != nil {
		t.Fatalf("expected platform_admin read without company scope to pass, got %v", err)
	}
}

func TestPlatformAdminUnscopedAccessLevel(t *testing.T) {
	tests := []struct {
		name   string
		entity string
		action string
		want   slog.Level
	}{
		{name: "global module read", entity: "Module", action: plugincaps.ActionView, want: slog.LevelInfo},
		{name: "unscoped tenant catalogue read", entity: "Tenant", action: plugincaps.ActionView, want: slog.LevelInfo},
		{name: "global module mutation", entity: "Module", action: plugincaps.ActionEdit, want: slog.LevelWarn},
		{name: "tenant scoped read", entity: "Product", action: plugincaps.ActionView, want: slog.LevelWarn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := platformAdminUnscopedAccessLevel(tt.entity, tt.action); got != tt.want {
				t.Fatalf("platformAdminUnscopedAccessLevel(%q, %q)=%s want %s", tt.entity, tt.action, got, tt.want)
			}
		})
	}
}

func TestValidateScope_PlatformAdminRequiresTenantForUnscopedAccess(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		Role: "platform_admin",
	})

	if err := validateEntityReadScope(ctx, "product"); err == nil {
		t.Fatal("expected platform_admin unscoped read to require tenant or break-glass")
	}
	if err := validateEntityWriteScope(ctx, "product"); err == nil {
		t.Fatal("expected platform_admin unscoped write to require tenant scope")
	}
}

func TestValidateScope_PlatformAdminBreakGlassAllowsReadOnly(t *testing.T) {
	ctx := breakglass.WithContext(t.Context(), true, "audit review")
	ctx = tenant.WithScope(ctx, tenant.Scope{
		Role: "platform_admin",
	})

	if err := validateEntityReadScope(ctx, "product"); err != nil {
		t.Fatalf("expected break-glass read without tenant to pass, got %v", err)
	}
	if err := validateEntityWriteScope(ctx, "product"); err == nil {
		t.Fatal("expected break-glass to block unscoped writes")
	}
}

func TestValidateMutationScope_RequiresCompanyForCompanyScopedEntity(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		TenantID: "ten-1",
		Role:     "tenant_admin",
	})

	if err := validateEntityWriteScope(ctx, "sale"); err == nil {
		t.Fatal("expected missing company scope for sale")
	}
}

func TestValidateScope_AllowsTenantScopedEntityWithoutCompany(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		TenantID: "ten-1",
		Role:     "tenant_admin",
	})

	if err := validateEntityReadScope(ctx, "userrole"); err != nil {
		t.Fatalf("expected userrole read without company scope to pass, got %v", err)
	}
	if err := validateEntityWriteScope(ctx, "userrole"); err != nil {
		t.Fatalf("expected userrole write without company scope to pass, got %v", err)
	}
}

func TestValidateReadScope_RequiresTenantForTenantScopedEntity(t *testing.T) {
	ctx := tenant.WithScope(t.Context(), tenant.Scope{
		CompanyID: "cmp-1",
		Role:      "manager",
	})
	if err := validateEntityReadScope(ctx, "product"); err == nil {
		t.Fatal("expected missing tenant scope for product read")
	}
}
