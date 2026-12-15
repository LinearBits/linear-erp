package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestPostgresUserRepository_Create_ScopeValidation(t *testing.T) {
	repo := &postgresUserRepository{}

	tests := []struct {
		name      string
		scope     tenant.Scope
		user      types.User
		wantError string
	}{
		{
			name:      "Rejects empty tenant scope when not bootstrap or admin",
			scope:     tenant.Scope{},
			user:      types.User{Email: "test@example.com"},
			wantError: "create user: tenant scope required",
		},
		{
			name: "Rejects tenant_id during tenant bootstrap mode",
			scope: tenant.Scope{
				SignupMode: tenant.SignupModeTenantBootstrap,
			},
			user: types.User{
				TenantID: "tenant-123",
				Email:    "test@example.com",
			},
			wantError: "create user: tenant_id not allowed during tenant bootstrap",
		},
		{
			name: "Rejects mismatched tenant_id for non-admin",
			scope: tenant.Scope{
				TenantID: "tenant-aaa",
				Role:     "viewer",
			},
			user: types.User{
				TenantID: "tenant-bbb",
				Email:    "test@example.com",
			},
			wantError: "create user: tenant_id does not match request scope",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tc.scope)
			u := tc.user
			err := repo.Create(ctx, &u)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantError)
			}
			if !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("expected error containing %q, got: %v", tc.wantError, err)
			}
		})
	}
}

func TestPostgresUserRepository_Upsert_ScopeValidation(t *testing.T) {
	repo := &postgresUserRepository{}

	ctx := tenant.WithScope(context.Background(), tenant.Scope{})
	u := types.User{
		TenantID: "tenant-123",
		Email:    "test@example.com",
	}

	err := repo.Upsert(ctx, &u)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	expected := "upsert user: tenant scope required for update path"
	if !strings.Contains(err.Error(), expected) {
		t.Fatalf("expected error containing %q, got: %v", expected, err)
	}
}
