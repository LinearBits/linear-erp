package pluginkit

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestCompanyHasAppsAsksAsTheCompany(t *testing.T) {
	asked := []string{}
	enabled := func(ctx context.Context, tenantID, pluginID string) bool {
		scope := tenant.FromContext(ctx)
		asked = append(asked, scope.TenantID+"/"+scope.CompanyID+"/"+tenantID+"/"+pluginID)
		return pluginID != "assets"
	}
	ctx := tenant.BypassContext(context.Background())
	if !CompanyHasApps(ctx, enabled, "t1", "c1", "finance") {
		t.Fatal("finance is on")
	}
	if CompanyHasApps(ctx, enabled, "t1", "c1", "assets", "finance") {
		t.Fatal("assets is off")
	}
	if want := []string{"t1/c1/t1/finance", "t1/c1/t1/assets"}; len(asked) != 2 || asked[0] != want[0] || asked[1] != want[1] {
		t.Fatalf("asked %v, want %v", asked, want)
	}
	if !CompanyHasApps(ctx, nil, "t1", "c1", "assets") {
		t.Fatal("without a reader every app is on")
	}
}
