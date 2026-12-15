package auditscope

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestContextForAudit_TenantOnly(t *testing.T) {
	user := &types.User{
		ID:       "u1",
		TenantID: "t1",
	}
	ctx := ContextForAudit(context.Background(), user)
	if got := tenant.FromContext(ctx).TenantID; got != "t1" {
		t.Fatalf("tenant_id = %q, want t1", got)
	}
	if got := tenant.FromContext(ctx).CompanyID; got != "" {
		t.Fatalf("company_id = %q, want empty", got)
	}
}

func TestContextForAudit_FallsBackToRequestScope(t *testing.T) {
	base := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "host-tenant",
		UserID:   "actor-1",
	})
	ctx := ContextForAudit(base, nil)
	if got := tenant.FromContext(ctx).TenantID; got != "host-tenant" {
		t.Fatalf("tenant_id = %q, want host-tenant", got)
	}
}

func TestContextForAudit_NoTenantReturnsOriginal(t *testing.T) {
	base := context.Background()
	if got := ContextForAudit(base, &types.User{ID: "u1"}); got != base {
		t.Fatal("expected original context when tenant scope is unavailable")
	}
}
