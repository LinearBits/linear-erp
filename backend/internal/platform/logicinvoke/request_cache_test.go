package logicinvoke

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/rulecache"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// The decisions collector starts the operation's cache.
func TestWithDecisionsStartsTheCache(t *testing.T) {
	ctx, _ := WithDecisions(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}))
	calls := 0
	if _, err := rulecache.Load(ctx, "source", "k", func() (string, error) { calls++; return "v", nil }); err != nil {
		t.Fatal(err)
	}
	nested, _ := WithDecisions(ctx)
	if _, err := rulecache.Load(nested, "source", "k", func() (string, error) { calls++; return "v", nil }); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("a nested collector must share the operation's cache, loaded %d", calls)
	}
}
