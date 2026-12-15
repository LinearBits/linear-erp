package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestServices_ChangeEmployeePIN_ByUserID(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Employee", map[string]any{
		"id": "e1", "tenant_id": "t1", "company_id": "c1", "user_id": "u1",
	})
	svc := NewServices(testDeps(crud.NewCRUDPort(repo), &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})

	if err := svc.Credentials.ChangeEmployeePIN(ctx, "u1", "", "4321"); err != nil {
		t.Fatalf("ChangeEmployeePIN: %v", err)
	}
}

func TestServices_ChangeEmployeePIN_NotFound(t *testing.T) {
	svc := NewServices(testDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository()), &stubUserRepo{}, nil), &stubUserRepo{})
	if err := svc.Credentials.ChangeEmployeePIN(context.Background(), "missing", "", "1234"); err == nil {
		t.Fatal("expected not found")
	}
}
