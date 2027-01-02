package tenant

import (
	"context"
	"testing"
)

func TestResolveScopePreservesPlatformOwnerFlag(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{
		TenantID:      "t-1",
		CompanyID:     "c-1",
		UserID:        "u-owner",
		Role:          "platform_admin",
		PlatformOwner: true,
	})
	resolved, err := ResolveScope(ctx, "t-1", "c-1")
	if err != nil {
		t.Fatalf("ResolveScope failed: %v", err)
	}
	if !resolved.PlatformOwner {
		t.Fatalf("expected PlatformOwner to be preserved on ResolvedScope, got %+v", resolved.Scope)
	}
}
