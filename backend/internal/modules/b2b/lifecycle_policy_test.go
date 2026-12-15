package b2b_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestGenericWriteKeepsB2bContractsDraft(t *testing.T) {
	draft := map[string]any{"status": "draft", "contract_number": "B2B-1"}
	if err := entitypolicy.PrepareGenericUpdate("B2bContract", draft, map[string]any{"contract_number": "B2B-2"}); err != nil {
		t.Fatalf("editing a draft contract: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("B2bContract", draft, map[string]any{"status": "active"}); err == nil {
		t.Fatal("expected a generic activate to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("B2bContract", draft, map[string]any{"status": "pending"}); err == nil {
		t.Fatal("expected a generic pending status to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("B2bContract", map[string]any{"status": "active"}, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("expected returning an active contract to draft to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("B2bContract", map[string]any{"contract_number": "B2B-1", "status": "terminated"}); err == nil {
		t.Fatal("expected a generic create as terminated to fail")
	}
	if err := entitypolicy.PrepareGenericCreate("B2bContract", map[string]any{"contract_number": "B2B-1", "status": "draft"}); err != nil {
		t.Fatalf("creating a draft contract: %v", err)
	}
}

// A terminated contract leaves the list by archive but keeps its history; an
// active one is terminated first.
func TestTerminatedB2bContractArchivesButIsNotDeleted(t *testing.T) {
	terminated := map[string]any{"status": "terminated"}
	if err := entitypolicy.CheckGenericArchive("B2bContract", terminated); err != nil {
		t.Fatalf("archiving a terminated contract: %v", err)
	}
	if err := entitypolicy.CheckGenericDelete("B2bContract", terminated); err == nil {
		t.Fatal("expected deleting a terminated contract to fail")
	}
	err := entitypolicy.CheckGenericArchive("B2bContract", map[string]any{"status": "active"})
	if err == nil || err.Error() == "" {
		t.Fatal("expected archiving an active contract to fail")
	}
}
