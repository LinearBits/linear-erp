package logic

import (
	"testing"

	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
)

func TestExecuteLogic_TableRuleRecordsTheRowsThatMatched(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	ctx := authorCtx()
	fake.addDraftTable(ctx, creditCheck, "Company table", creditTable(t, "held"))

	got := simulate(t, s, ctx, creditCheck)
	if got.Error != "" {
		t.Fatalf("simulate: %s", got.Error)
	}
	path, ok := got.Trace["decision_path"].([]DecisionPathStep)
	if !ok || len(path) == 0 {
		t.Fatalf("trace has no decision path: %#v", got.Trace)
	}
	var matched []string
	for _, step := range path {
		if step.Type == "decisionTableNode" {
			matched = append(matched, step.MatchedRules...)
		}
	}
	if len(matched) != 1 {
		t.Fatalf("matched rows = %v, want the one row of the table", matched)
	}
}

func TestDecisionPathLeavesTheDataOut(t *testing.T) {
	path := DecisionPath([]plogic.TraceStep{{
		NodeID: "t", Name: "Table", Type: "decisionTableNode", Order: 1,
		Input: map[string]any{"amount": 1}, Output: map[string]any{"ok": true},
		MatchedRules: []string{"r1"},
	}})
	if len(path) != 1 || path[0].NodeID != "t" || path[0].MatchedRules[0] != "r1" {
		t.Fatalf("path = %+v", path)
	}
}
