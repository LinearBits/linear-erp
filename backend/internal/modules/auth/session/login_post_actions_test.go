package session

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

func TestSyncLoginUserRole_callsEnsureUserRole(t *testing.T) {
	var called bool
	svc := &Service{
		roles: &fakeRoles{
			ensureUserRole: func(_ context.Context, userID, roleType, tenantID, companyID string) error {
				called = true
				if userID != "u1" || roleType != "tenant_admin" || tenantID != "t1" || companyID != "c1" {
					t.Fatalf("userID=%q roleType=%q tenantID=%q companyID=%q", userID, roleType, tenantID, companyID)
				}
				return nil
			},
		},
	}
	svc.syncLoginUserRole(
		context.Background(),
		&Identity{TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"},
		&types.User{ID: "u1"},
	)
	if !called {
		t.Fatal("expected EnsureUserRole to be called")
	}
}

func TestSyncLoginUserRole_skipsExistingAssignmentAcrossCompanyFallback(t *testing.T) {
	var ensureCalled bool
	svc := &Service{
		roles: &fakeRoles{
			findActiveUserRole: func(context.Context, string, string, string, string) (map[string]any, error) {
				return map[string]any{"company_id": "other-company"}, nil
			},
			ensureUserRole: func(context.Context, string, string, string, string) error {
				ensureCalled = true
				return nil
			},
		},
	}

	svc.syncLoginUserRole(
		context.Background(),
		&Identity{TenantID: "t1", CompanyID: "c1", Role: "manager"},
		&types.User{ID: "u1"},
	)
	if ensureCalled {
		t.Fatal("login must not mint a duplicate role for a fallback company")
	}
}

func TestSyncLoginUserRole_skipsPlatformAdmin(t *testing.T) {
	var called bool
	svc := &Service{
		roles: &fakeRoles{
			ensureUserRole: func(context.Context, string, string, string, string) error {
				called = true
				return nil
			},
		},
	}
	svc.syncLoginUserRole(
		context.Background(),
		&Identity{Role: "platform_admin"},
		&types.User{ID: "u1"},
	)
	if called {
		t.Fatal("platform_admin should not sync user_roles")
	}
}

func TestSyncLoginUserRole_skipsWithoutTenant(t *testing.T) {
	var called bool
	svc := &Service{
		roles: &fakeRoles{
			ensureUserRole: func(context.Context, string, string, string, string) error {
				called = true
				return nil
			},
		},
	}
	svc.syncLoginUserRole(
		context.Background(),
		&Identity{Role: "tenant_admin"},
		&types.User{ID: "u1", RoleType: "tenant_admin"},
	)
	if called {
		t.Fatal("expected skip when tenant_id missing")
	}
}
