package assets_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsFixedAssetsDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("FixedAsset", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	for _, status := range []string{"pending", "active", "disposed", "archived"} {
		if err := entitypolicy.PrepareGenericCreate("FixedAsset", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	if err := entitypolicy.PrepareGenericUpdate("FixedAsset", map[string]any{"status": "draft"}, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected acquiring by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("FixedAsset", map[string]any{"status": "active"}, map[string]any{"status": "disposed"}); err == nil {
		t.Fatal("expected disposing by a direct update to fail")
	}
}
