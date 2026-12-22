package authcore

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestDataScopeType(t *testing.T) {
	for _, tc := range []struct {
		scope tenant.Scope
		want  string
	}{
		{tenant.Scope{UserID: "u1", Role: "cashier"}, "own"},
		{tenant.Scope{UserID: "u1", Role: "sales_rep"}, "own"},
		{tenant.Scope{UserID: "u1", Role: "manager"}, "company"},
		{tenant.Scope{UserID: "u1", Role: "tenant_admin"}, "all"},
		{tenant.Scope{}, "company"},
	} {
		if got := DataScopeType(tenant.WithScope(context.Background(), tc.scope), ""); got != tc.want {
			t.Errorf("%q: DataScopeType = %q, want %q", tc.scope.Role, got, tc.want)
		}
	}
}
