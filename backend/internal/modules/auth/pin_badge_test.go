package auth

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestServices_ChangeEmployeePINDirect(t *testing.T) {
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := context.Background()

	// Create employee first
	repo.data["Employee"] = map[string]map[string]any{
		"e1": {"id": "e1"},
	}

	err := svc.Credentials.ChangeEmployeePINDirect(ctx, "e1", "", "1234")
	if err != nil {
		t.Fatalf("ChangeEmployeePINDirect: %v", err)
	}
}

func TestServices_VerifyEmployeePIN_crossCompanyUserRole(t *testing.T) {
	pinHash, err := bcrypt.GenerateFromPassword([]byte("1111"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", TenantID: "t1", Email: "staff@example.com", Status: "active"},
		},
		rolesByUserID: map[string]string{"u1": "cashier"},
		activeCompanyRoles: map[string][]string{
			"u1": {"c-noor"},
		},
	}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c-noor"})

	repo.data["Employee"] = map[string]map[string]any{
		"e-totsy": {
			"id":                "e-totsy",
			"tenant_id":         "t1",
			"company_id":        "c-totsy",
			"user_id":           "u1",
			"pos_pin_hash":      string(pinHash),
			"employment_status": "active",
			"pos_role":          "cashier",
		},
	}

	_, err = svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		UserID:    "u1",
		PIN:       "1111",
		CompanyID: "c-noor",
	})
	if err == nil {
		t.Fatal("expected PIN lookup to stay in the session company, not use another company's employee row")
	}
}

func TestServices_VerifyEmployeePIN_suspendedLinkedUser(t *testing.T) {
	pinHash, err := bcrypt.GenerateFromPassword([]byte("1111"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"u1": {ID: "u1", TenantID: "t1", Email: "staff@example.com", Status: "suspended"},
		},
		rolesByUserID: map[string]string{"u1": "cashier"},
	}
	repo := newStubEntityRepo()
	svc := NewServices(testDeps(repo, userRepo, nil), userRepo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	repo.data["Employee"] = map[string]map[string]any{
		"e1": {
			"id":                "e1",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"user_id":           "u1",
			"pos_pin_hash":      string(pinHash),
			"employment_status": "active",
			"pos_role":          "cashier",
		},
	}

	_, err = svc.Credentials.VerifyEmployeePIN(ctx, types.VerifyEmployeePINRequest{
		UserID:    "u1",
		PIN:       "1111",
		CompanyID: "c1",
	})
	if err == nil {
		t.Fatal("expected error for suspended linked user")
	}
	if err.Error() != types.ErrUserSuspended.Error() {
		t.Errorf("expected types.ErrUserSuspended error, got: %v", err)
	}
}
