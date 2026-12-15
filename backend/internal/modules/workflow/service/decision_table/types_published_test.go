package decision_table

import "testing"

func TestTablesPublished(t *testing.T) {
	if TablesPublished(nil) {
		t.Fatal("no tables is not a published rule")
	}
	if !TablesPublished([]DecisionTable{{DraftStatus: "published"}, {DraftStatus: "published"}}) {
		t.Fatal("all published tables make a published rule")
	}
	if TablesPublished([]DecisionTable{{DraftStatus: "published"}, {DraftStatus: "draft"}}) {
		t.Fatal("an edited table makes the rule a draft")
	}
}
