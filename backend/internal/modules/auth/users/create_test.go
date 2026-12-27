package users

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestValidateNewUserCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	// mock company existence
	repo.Seed("Company", map[string]any{
		"id":        "c1",
		"tenant_id": "t1",
	})
	userRepo := &fakeUsers{companyTenantIDs: map[string]string{"c1": "t1"}}

	svc := newTestService(t, Deps{Users: userRepo, CRUD: crud.NewCRUDPort(repo)})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1",
		Role:     "platform_admin", // bypasses access check
	})

	err := svc.validateNewUserCompany(ctx, "t1", "c1")
	if err != nil {
		t.Fatalf("expected valid company to pass validation, got: %v", err)
	}

	err = svc.validateNewUserCompany(ctx, "t1", "c2") // c2 does not exist
	if err == nil {
		t.Fatal("expected validation to fail for non-existent company")
	}
}

func TestResolveCreateUserTenant(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t-scope",
	})

	// Provided tenant should match scope unless platform admin.
	tenantID, err := resolveCreateUserTenant(ctx, "t-scope", "employee")
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	// According to tenant.ResolveScope, scope takes precedence if provided, but let's just ensure it doesn't fail.
	if tenantID == "" {
		t.Fatal("expected tenantID to be resolved")
	}

	// Without scope, and not platform admin, it should fail
	ctxEmpty := context.Background()
	_, err = resolveCreateUserTenant(ctxEmpty, "", "employee")
	if err == nil {
		t.Fatal("expected error when tenant is missing and role is not platform_admin")
	}

	// Platform admin can skip tenant
	_, err = resolveCreateUserTenant(ctxEmpty, "", "platform_admin")
	if err != nil {
		t.Fatalf("expected no error for platform_admin without tenant, got: %v", err)
	}
}

func TestPublishUserCreated(t *testing.T) {
	outbox := &recordingOutbox{}
	svc := newTestService(t, Deps{Outbox: outbox})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "admin"})
	if err := svc.publishUserCreated(ctx, &types.User{ID: "u-new", TenantID: "t1", DefaultCompanyID: "c1", Email: "new@example.com"}, "cashier"); err != nil {
		t.Fatal(err)
	}
	var got []events.Type
	found := false
	for _, e := range outbox.events {
		got = append(got, e.Type)
		if e.Type == events.UserCreated {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing UserCreated in %v", got)
	}
}

func TestCreateUser_RolesListPopulatesUserCreatedRole(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1"})
	userRepo := &fakeUsers{companyTenantIDs: map[string]string{"c1": "t1"}}
	outbox := &recordingOutbox{}
	svc := newTestService(t, Deps{Users: userRepo, CRUD: crud.NewCRUDPort(repo), Outbox: outbox})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "tenant_admin"})

	user, err := svc.CreateUser(ctx, types.CreateUserInput{
		Email:     "multi@example.com",
		Password:  "Pass1word!2026",
		TenantID:  "t1",
		CompanyID: "c1",
		Roles: []plugincaps.CompanyRole{
			{RoleType: "cashier"},
			{RoleType: "manager"},
		},
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if user.RoleType != "manager" {
		t.Fatalf("user.RoleType = %q, want manager", user.RoleType)
	}
	for _, e := range outbox.events {
		if e.Type == events.UserCreated {
			if got := e.Payload["role"]; got != "manager" {
				t.Fatalf("user.created role = %v, want manager", got)
			}
			return
		}
	}
	t.Fatal("user.created event not published")
}

// A new account's email that HR already gave an employee of the company
// links the account to that employee instead of recording the person twice.
func TestEmployeeForNewUser(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee",
		map[string]any{"id": "e-free", "tenant_id": "t1", "company_id": "c1", "email": "free@example.com", "full_name": "Free", "employment_status": "active"},
		map[string]any{"id": "e-linked", "tenant_id": "t1", "company_id": "c1", "email": "linked@example.com", "full_name": "Linked", "user_id": "u-9"},
		map[string]any{"id": "e-archived", "tenant_id": "t1", "company_id": "c1", "email": "gone@example.com", "full_name": "Gone", "archived": true},
		map[string]any{"id": "e-other", "tenant_id": "t1", "company_id": "c2", "email": "other@example.com", "full_name": "Other"},
	)
	svc := newTestService(t, Deps{CRUD: crud.NewCRUDPort(repo)})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "platform_admin"})

	for email, want := range map[string]string{"free@example.com": "e-free", " FREE@example.com ": "e-free", "new@example.com": "", "other@example.com": ""} {
		got, err := svc.employeeForNewUser(ctx, "t1", "c1", email)
		if err != nil || got != want {
			t.Errorf("%q: got %q (%v), want %q", email, got, err, want)
		}
	}
	for _, email := range []string{"linked@example.com", "gone@example.com"} {
		if _, err := svc.employeeForNewUser(ctx, "t1", "c1", email); err == nil || !apperr.IsConflict(err) {
			t.Errorf("%s: err = %v, want a conflict", email, err)
		}
	}
}
