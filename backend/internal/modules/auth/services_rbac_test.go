package auth

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestRequireManagedUserTarget_SelfAccess(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", Role: "cashier"})
	got, err := access.RequireManagedUserTarget(ctx, "")
	if err != nil || got != "u1" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}
