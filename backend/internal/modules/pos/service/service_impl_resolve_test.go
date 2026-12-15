package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestDefaultService_ResolvePosRegisterContext_Success(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	out, err := svc.ResolvePosRegisterContext(ctx, types.ResolveRegisterRequest{RegisterID: "reg-1"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Register == nil || out.Register.TenantID != "t1" || out.Register.CompanyID != "c1" {
		t.Fatalf("%+v", out.Register)
	}
}

func TestDefaultService_ResolvePosRegisterContext_ResolvesRegister(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1"})
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	out, err := svc.ResolvePosRegisterContext(ctx, types.ResolveRegisterRequest{
		RegisterID: "reg-1",
		TenantID:   "t1",
		CompanyID:  "c1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Register == nil || out.Register.ID != "reg-1" {
		t.Fatalf("%+v", out.Register)
	}
}

func TestDefaultService_ResolvePosRegisterContext_RequiresRegisterID(t *testing.T) {
	svc := NewService(POSTestDeps(crud.NewCRUDPort(testutil.NewMockEntityRepository())), testPOSRepo(testutil.NewMockEntityRepository()))
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	_, err := svc.ResolvePosRegisterContext(ctx, types.ResolveRegisterRequest{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDefaultService_ResolvePosRegisterContext_RegisterNotFound(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	svc := newPOSTestService(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	_, err := svc.ResolvePosRegisterContext(ctx, types.ResolveRegisterRequest{RegisterID: "missing"})
	if err == nil {
		t.Fatal("expected error")
	}
}
