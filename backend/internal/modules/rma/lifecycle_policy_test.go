package rma_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsRmaRequestsDraft(t *testing.T) {
	draft := map[string]any{"status": "draft", "reason": "Defective"}
	if err := entitypolicy.PrepareGenericUpdate("RmaRequest", draft, map[string]any{"reason": "Broken on arrival"}); err != nil {
		t.Fatalf("editing a draft request: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("RmaRequest", draft, map[string]any{"status": "submitted"}); err == nil {
		t.Fatal("expected a generic submit to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("RmaRequest", draft, map[string]any{"status": "closed"}); err == nil {
		t.Fatal("expected a generic close to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("RmaRequest", map[string]any{"status": "approved"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected reopening an approved request to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("RmaRequest", map[string]any{"reason": "Defective", "status": "approved"}); err == nil {
		t.Fatal("expected a generic create as approved to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("RmaRequest", map[string]any{"reason": "Defective", "status": "draft"}); err != nil {
		t.Fatalf("creating a draft request: %v", err)
	}
}
