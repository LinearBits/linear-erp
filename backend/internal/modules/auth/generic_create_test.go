package auth

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/users"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenericUserCreateUsesUnrecoverableCredential(t *testing.T) {
	prepared := map[string]any{"password": "ClientSuppliedPassword!123"}
	if err := users.PrepareGenericUserCreate(context.Background(), prepared); err != nil {
		t.Fatalf("PrepareGenericUserCreate: %v", err)
	}
	hash, _ := prepared["password_hash"].(string)
	if hash == "" {
		t.Fatal("expected an internally generated password hash")
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("ClientSuppliedPassword!123")) == nil {
		t.Fatal("generic CRUD must not turn a client-supplied raw password into a login credential")
	}

	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	svc := NewServices(testDeps(port, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "tenant-1", UserID: "actor-1"})

	created, err := svc.UserCRUD.Create(ctx, map[string]any{
		"email":    "generic-user@example.com",
		"password": "ClientSuppliedPassword!123",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, ok := created["password"]; ok {
		t.Fatal("raw password leaked into the create response")
	}
	if _, ok := created["password_hash"]; ok {
		t.Fatal("password hash leaked into the create response")
	}
}

func TestGenericUserRoleCreateUsesAuthenticatedActor(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	port := crud.NewCRUDPort(repo)
	svc := NewServices(testDeps(port, &stubUserRepo{}, nil), &stubUserRepo{})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "tenant-1",
		CompanyID: "company-1",
		UserID:    "actor-1",
	})

	created, err := svc.UserRoleCRUD.Create(ctx, map[string]any{"role_type": "member"})
	if err != nil {
		t.Fatalf("Create UserRole: %v", err)
	}
	if created["auth_user_id"] != "actor-1" || created["assigned_by"] != "actor-1" {
		t.Fatalf("trusted actor fields = %#v", created)
	}
}
