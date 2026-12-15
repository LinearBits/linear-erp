package tenant

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func TestWithRowScope(t *testing.T) {
	ctx := WithRowScope(context.Background(), map[string]any{
		"tenant_id":  " t1 ",
		"company_id": "c1",
	})
	scope := FromContext(ctx)
	if scope.TenantID != "t1" || scope.CompanyID != "c1" {
		t.Fatalf("scope = %+v", scope)
	}
	if logging.TenantIDFromContext(ctx) != "t1" || logging.CompanyIDFromContext(ctx) != "c1" {
		t.Fatalf("log tenant=%q company=%q", logging.TenantIDFromContext(ctx), logging.CompanyIDFromContext(ctx))
	}
}
