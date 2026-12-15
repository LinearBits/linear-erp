package session

import (
	"context"
	"testing"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type switchCompanyUserRepo struct {
	authrepo.UserRepository
}

func (*switchCompanyUserRepo) GetUserCompaniesForJWT(context.Context, string) ([]claims.CompanyClaim, error) {
	return []claims.CompanyClaim{{ID: "company-1"}}, nil
}

func TestSwitchCompanyUsesCurrentElevatedRoleWithLowerCompanyRole(t *testing.T) {
	jwtManager := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)
	companyRoleLookups := 0
	repo := &switchCompanyUserRepo{UserRepository: &fakeUserRepo{
		findByID: func(context.Context, string) (*authtypes.User, error) {
			return &authtypes.User{ID: "user-1", Email: "admin@example.com", Status: "active"}, nil
		},
		getEffectiveRoleForUser: func(context.Context, string) (string, error) {
			return "owner", nil
		},
		userHasActiveRoleForCompany: func(context.Context, string, string) (bool, error) {
			return true, nil
		},
		getCompanyTenantID: func(context.Context, string) (string, error) {
			return "tenant-1", nil
		},
		getRoleForCompany: func(context.Context, string, string) (*authrepo.ResolvedRoleIdentity, error) {
			companyRoleLookups++
			return &authrepo.ResolvedRoleIdentity{RoleType: "manager"}, nil
		},
	}}

	svc := newTestService(Deps{JWT: jwtManager, Users: repo})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-old",
		UserID:    "user-1",
		Role:      "tenant_admin",
	})
	result, err := svc.SwitchCompany(ctx, "company-1")
	if err != nil {
		t.Fatal(err)
	}
	tokenClaims, err := jwtManager.ValidateToken(context.Background(), result.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if tokenClaims.Role != "owner" || tokenClaims.CompanyID != "company-1" {
		t.Fatalf("claims role=%q company=%q", tokenClaims.Role, tokenClaims.CompanyID)
	}
	if companyRoleLookups != 0 {
		t.Fatalf("tenant-level role must outrank the lower company assignment; lookups=%d", companyRoleLookups)
	}
}

func TestSwitchCompanyDoesNotCarrySourceCompanyAdminRole(t *testing.T) {
	repo := &switchCompanyUserRepo{UserRepository: &fakeUserRepo{
		findByID: func(context.Context, string) (*authtypes.User, error) {
			return &authtypes.User{ID: "user-1", Email: "admin@example.com", Status: "active"}, nil
		},
		getCompanyTenantID: func(context.Context, string) (string, error) {
			return "tenant-1", nil
		},
		getEffectiveRoleForUser: func(ctx context.Context, _ string) (string, error) {
			if tenant.FromContext(ctx).CompanyID == "company-old" {
				return "tenant_admin", nil
			}
			return "manager", nil
		},
		userHasActiveRoleForCompany: func(context.Context, string, string) (bool, error) {
			return false, nil
		},
	}}
	svc := newTestService(Deps{Users: repo})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-old", UserID: "user-1", Role: "tenant_admin",
	})
	if _, err := svc.SwitchCompany(ctx, "company-1"); err == nil {
		t.Fatal("source-company admin role allowed access without a role in the requested company")
	}
}

func TestSwitchCompanyDoesNotCarryRevokedTenantAdminRole(t *testing.T) {
	jwtManager := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)
	hasCompanyRole := false
	repo := &switchCompanyUserRepo{UserRepository: &fakeUserRepo{
		findByID: func(context.Context, string) (*authtypes.User, error) {
			return &authtypes.User{ID: "user-1", Email: "admin@example.com", Status: "active"}, nil
		},
		getCompanyTenantID: func(context.Context, string) (string, error) {
			return "tenant-1", nil
		},
		getEffectiveRoleForUser: func(context.Context, string) (string, error) {
			return "manager", nil
		},
		userHasActiveRoleForCompany: func(context.Context, string, string) (bool, error) {
			return hasCompanyRole, nil
		},
		getRoleForCompany: func(context.Context, string, string) (*authrepo.ResolvedRoleIdentity, error) {
			return &authrepo.ResolvedRoleIdentity{RoleType: "manager"}, nil
		},
	}}
	svc := newTestService(Deps{JWT: jwtManager, Users: repo})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-old", UserID: "user-1", Role: "tenant_admin",
	})
	if _, err := svc.SwitchCompany(ctx, "company-1"); err == nil {
		t.Fatal("revoked tenant admin role allowed a company switch without a direct role")
	}
	hasCompanyRole = true
	result, err := svc.SwitchCompany(ctx, "company-1")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := jwtManager.ValidateToken(context.Background(), result.AccessToken)
	if err != nil || claims.Role != "manager" || claims.CompanyID != "company-1" {
		t.Fatalf("switched token retained stale authority: %+v, %v", claims, err)
	}
}

// A caller whose own user row is not visible under the current tenant RLS scope
// (e.g. a platform operator impersonating a tenant) must still have its verified
// principal resolved via the cross-tenant self-lookup — not fail with an infra
// 500. Here only findByIDForAuth is wired; the switch succeeds through it.
func TestSwitchCompanyResolvesPrincipalViaAuthLookup(t *testing.T) {
	jwtManager := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)
	authLookups := 0
	repo := &switchCompanyUserRepo{UserRepository: &fakeUserRepo{
		findByIDForAuth: func(context.Context, string) (*authtypes.User, error) {
			authLookups++
			return &authtypes.User{ID: "user-1", Email: "op@example.com", Status: "active"}, nil
		},
		getCompanyTenantID: func(context.Context, string) (string, error) {
			return "tenant-1", nil
		},
		getEffectiveRoleForUser: func(context.Context, string) (string, error) {
			return "owner", nil
		},
		userHasActiveRoleForCompany: func(context.Context, string, string) (bool, error) {
			return true, nil
		},
		getRoleForCompany: func(context.Context, string, string) (*authrepo.ResolvedRoleIdentity, error) {
			return &authrepo.ResolvedRoleIdentity{RoleType: "manager"}, nil
		},
	}}
	svc := newTestService(Deps{JWT: jwtManager, Users: repo})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "tenant-1", CompanyID: "company-old", UserID: "user-1", Role: "tenant_admin",
	})
	if _, err := svc.SwitchCompany(ctx, "company-1"); err != nil {
		t.Fatalf("expected cross-tenant principal resolution, got %v", err)
	}
	if authLookups == 0 {
		t.Fatal("SwitchCompany must resolve the caller via the cross-tenant auth lookup")
	}
}

func TestSwitchCompanyRejectsDirectRoleInAnotherTenant(t *testing.T) {
	jwtManager := platformauth.NewJWTManager("test-secret-test-secret-test-1234", time.Hour)
	companyAccessLookups := 0
	repo := &switchCompanyUserRepo{UserRepository: &fakeUserRepo{
		findByID: func(context.Context, string) (*authtypes.User, error) {
			return &authtypes.User{ID: "user-1", Email: "manager@example.com", Status: "active"}, nil
		},
		getCompanyTenantID: func(context.Context, string) (string, error) {
			return "tenant-2", nil
		},
		userHasActiveRoleForCompany: func(context.Context, string, string) (bool, error) {
			companyAccessLookups++
			return true, nil
		},
	}}

	svc := newTestService(Deps{JWT: jwtManager, Users: repo})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-old",
		UserID:    "user-1",
		Role:      "manager",
	})
	if _, err := svc.SwitchCompany(ctx, "company-foreign"); err == nil {
		t.Fatal("expected a foreign-tenant company to be rejected")
	}
	if companyAccessLookups != 0 {
		t.Fatalf("foreign-tenant company must be rejected before role lookup; lookups=%d", companyAccessLookups)
	}
}
