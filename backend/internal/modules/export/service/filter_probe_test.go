package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// ownRowAuthz reads like the employee rule: pay is readable on a row that
// names the caller (user_id = me), hidden on any other.
type ownRowAuthz struct{ authztest.DenyAll }

func (ownRowAuthz) ApplyDataScopeToFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

func (ownRowAuthz) StripReadRestrictedFields(_ context.Context, _ string, item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	own := item["user_id"] == "me"
	for k, v := range item {
		if k == "salary" && !own {
			continue
		}
		out[k] = v
	}
	return out
}

// The readability probe must not carry the caller's filter values: naming
// their own record in the filter made a pay filter pass as "my own row".
func TestExportFilterProbeUsesFieldNamesOnly(t *testing.T) {
	entitypolicy.Register("Employee", entitypolicy.Behavior{
		AllowedFilterFields: entitypolicy.MergeDefaultFilterFields("user_id"),
	})
	svc := &Service{repo: &mockExportRepo{}, authz: ownRowAuthz{}, maxRows: 10}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "me"})
	if _, err := svc.scopeFilters(ctx, "Employee", map[string]any{"user_id": "me", "salary": map[string]any{"$gte": 5000}}); err == nil {
		t.Fatal("a salary filter passed because the filter named the caller's own record")
	}
	if _, err := svc.scopeFilters(ctx, "Employee", map[string]any{"user_id": "me"}); err != nil {
		t.Fatalf("a filter on a readable field: %v", err)
	}
}
