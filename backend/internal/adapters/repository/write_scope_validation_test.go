package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestValidateWriteScope_userRoleTenantBootstrapWithoutTenantOK(t *testing.T) {
	err := validateWriteScope("userrole", tenant.Scope{
		SignupMode: tenant.SignupModeTenantBootstrap,
	})
	if err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}

func TestValidateWriteScope_userRoleWithoutTenantOrBootstrapFails(t *testing.T) {
	err := validateWriteScope("userrole", tenant.Scope{})
	if err == nil {
		t.Fatal("expected tenant scope error")
	}
}

func TestValidateReadScope_platformAdminCanReadGlobalWithoutTenant(t *testing.T) {
	const entity = "testglobalreadentity"
	entitypolicy.Register(entity, entitypolicy.Behavior{TenantScoped: true, Global: true})

	if err := validateReadScope(entity, tenant.Scope{Role: "platform_admin"}); err != nil {
		t.Fatalf("expected global read without tenant to pass for platform admin, got %v", err)
	}
	if err := validateWriteScope(entity, tenant.Scope{Role: "platform_admin"}); err == nil {
		t.Fatal("expected global write without tenant to still fail")
	}
	if err := validateReadScope(entity, tenant.Scope{}); err == nil {
		t.Fatal("expected anonymous global read without tenant to fail")
	}
}

func TestValidateWriteScope_userRoleSetupAdminWithoutTenantOK(t *testing.T) {
	err := validateWriteScope("userrole", tenant.Scope{Role: "setup_admin"})
	if err != nil {
		t.Fatalf("expected nil for setup_admin userrole write without tenant, got %v", err)
	}
}

func TestValidateReadScope_userRoleSetupAdminWithoutTenantOK(t *testing.T) {
	err := validateReadScope("userrole", tenant.Scope{Role: "setup_admin"})
	if err != nil {
		t.Fatalf("expected nil for setup_admin userrole read without tenant, got %v", err)
	}
}

func TestSearchPageQueryParts_UsesReadScope(t *testing.T) {
	const entity = "testglobalsearchentity"
	entitypolicy.Register(entity, entitypolicy.Behavior{TenantScoped: true, Global: true})

	repo := &PostgresEntityRepository{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{Role: "platform_admin"})
	_, _, _, _, _, err := repo.searchPageQueryParts(ctx, entity, "", nil, nil, 10, 0)
	// Read-scope must allow platform_admin global reads without tenant.
	// Failure here would be MissingTenantScopeError if write-scope were used.
	if err != nil {
		if strings.Contains(err.Error(), "tenant") {
			t.Fatalf("searchPageQueryParts used write-scope (tenant required): %v", err)
		}
		// Table resolution may fail for a synthetic entity; that is OK —
		// we only assert we did not reject for missing tenant scope.
	}

	anonCtx := tenant.WithScope(context.Background(), tenant.Scope{})
	_, _, _, _, _, err = repo.searchPageQueryParts(anonCtx, entity, "", nil, nil, 10, 0)
	if err == nil {
		t.Fatal("expected anonymous global search without tenant to fail")
	}
}
