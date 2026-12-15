package repository

import (
	"context"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestCreateUserRoleWithoutTenantScopeCannotTargetATenant(t *testing.T) {
	r := &PostgresEntityRepository{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "signup-1", Role: "setup_admin"})
	_, err := r.Create(ctx, "UserRole", map[string]any{
		"auth_user_id": "signup-1",
		"tenant_id":    "11111111-1111-1111-1111-111111111111",
		"role_type":    "tenant_admin",
	})
	if apperr.HTTPStatus(err) != 403 {
		t.Fatalf("expected 403, got %v", err)
	}
}
