package types

import "testing"

func TestWorkflowIsTableOnly(t *testing.T) {
	if (*Workflow)(nil).IsTableOnly() {
		t.Fatal("nil workflow")
	}
	if !(&Workflow{Representation: "TABLE_ONLY"}).IsTableOnly() {
		t.Fatal("table_only should match case-insensitively")
	}
	if (&Workflow{Representation: "graph"}).IsTableOnly() {
		t.Fatal("graph workflows are not table-only")
	}
}

func TestNormalizeTags(t *testing.T) {
	got := NormalizeTags([]string{" entity:Product ", "entity:Product", "", "  ", "sale"})
	if len(got) != 2 || got[0] != "entity:Product" || got[1] != "sale" {
		t.Fatalf("got %#v", got)
	}
	if NormalizeTags(nil) != nil {
		t.Fatal("expected nil for empty input")
	}
}
