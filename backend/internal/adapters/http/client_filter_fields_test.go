package http

import (
	"context"
	"slices"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A JSON path filter tests both its column and the record field it names, so
// a role that may not read salary cannot filter raw_payload->>'salary'.
func TestClientFilterFields_JSONPathNamesItsKey(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c"})
	got := clientFilterFields(ctx, map[string]any{"raw_payload->>'salary'": map[string]any{"$gt": 1}, "status": "active", "company_id": "x"})
	for _, want := range []string{"raw_payload", "salary", "status"} {
		if !slices.Contains(got, want) {
			t.Fatalf("fields %v miss %q", got, want)
		}
	}
	if slices.Contains(got, "company_id") {
		t.Fatalf("session-scoped company_id is not a client filter: %v", got)
	}
}

func TestEnsureFunctionPermission_NilRegistryFailsClosed(t *testing.T) {
	if err := ensureFunctionPermission(context.Background(), nil, nil, "anything"); err == nil {
		t.Fatal("a handler without a function registry must refuse, not panic or allow")
	}
}
