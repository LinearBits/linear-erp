package support_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsSupportCasesOpen(t *testing.T) {
	open := map[string]any{"status": "open", "subject": "Login"}
	if err := entitypolicy.PrepareGenericUpdate("SupportCase", open, map[string]any{"subject": "Login issue"}); err != nil {
		t.Fatalf("editing an open case: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("SupportCase", open, map[string]any{"status": "closed"}); err == nil {
		t.Fatal("expected a generic update to closed to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("SupportCase", map[string]any{"subject": "Login", "status": "resolved"}); err == nil {
		t.Fatal("expected a generic create in resolved to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("SupportCase", map[string]any{"subject": "Login", "status": "open"}); err != nil {
		t.Fatalf("creating an open case: %v", err)
	}
}
