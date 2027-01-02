package promotions_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsPromotionsDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("Promotion", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	for _, status := range []string{"active", "paused", "expired", "cancelled"} {
		if err := entitypolicy.PrepareGenericCreate("Promotion", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected a generic create as %s to fail", status)
		}
	}
	draft := map[string]any{"status": "draft"}
	if err := entitypolicy.PrepareGenericUpdate("Promotion", draft, map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("echoing draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("Promotion", draft, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected launching by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Promotion", draft, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected cancelling by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Promotion", map[string]any{"status": "active"}, map[string]any{"status": "paused"}); err == nil {
		t.Fatal("expected pausing by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("Promotion", map[string]any{"status": "expired"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected an expired promotion to stay expired")
	}
}

func TestFinalizedPromotionsArchiveWhileActiveStayProtected(t *testing.T) {
	for _, status := range []string{"draft", "expired", "cancelled"} {
		if err := entitypolicy.CheckGenericArchive("Promotion", map[string]any{"status": status}); err != nil {
			t.Fatalf("archiving %s promotion: %v", status, err)
		}
	}
	for _, status := range []string{"active", "paused"} {
		if err := entitypolicy.CheckGenericArchive("Promotion", map[string]any{"status": status}); err == nil {
			t.Fatalf("expected archiving %s promotion to fail", status)
		}
	}
}
