package workflow

import (
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// waitRuleSource is the graph of a rule with a human step, in the shape of
// pos.session.close: the table decides, a wait step holds the run when the
// table says so, and the output follows the wait.
func waitRuleSource(skipWhen string) *logicsvc.Source {
	return &logicsvc.Source{Graph: wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			{ID: "in", Type: "logic-input"},
			{ID: "policy", Type: "decision-table", Metadata: map[string]string{"tableId": "rev:r1/tiers"}},
			{ID: "wait", Type: "logic-wait-signal", Metadata: map[string]string{"signalName": "tier.review", "skipWhen": skipWhen}},
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			{Source: "in", Target: "policy", SourceOutput: "payload", TargetInput: "input"},
			{Source: "policy", Target: "wait", SourceOutput: "context", TargetInput: "context"},
			{Source: "wait", Target: "out", SourceOutput: "result", TargetInput: "result"},
		},
	}}
}

// Evaluating a rule whose graph reaches a wait step answers with what the
// graph decided before the wait: only a process run goes on to wait. The wait
// step itself is reported as a step that could not wait here, not as
// completed, and that must not turn the evaluation into a failure: ERP
// callers read the decision (a POS close that needs a recount, an approval
// that needs an approver) from this answer.
func TestExecuteLogicGraph_AWaitStepEndsTheEvaluationWithTheDecisionSoFar(t *testing.T) {
	rev := publishedLogicRevision(t, "r1", "loyalty.calculate", workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{ID: "tiers", Name: "Tiers", Content: constantTableJDM(9, "gold")}},
	})
	s := newUnitServiceWithRevisions(rev)
	s.exec = NewExecutor(nodes.Default, nodes.Env{})
	input := map[string]any{"amount": 100.0, "customer_tier": "gold"}

	waiting := s.executeLogicGraph(unitCompanyCtx(), "loyalty.calculate", waitRuleSource("multiplier < 5"), input)
	if strings.Contains(waiting.Error, "signal") || strings.Contains(waiting.Error, "execution failed") {
		t.Fatalf("the evaluation failed at the wait step: %q", waiting.Error)
	}
	if waiting.Output["multiplier"] != 9.0 {
		t.Fatalf("output = %v (error %q), want the table's decision", waiting.Output, waiting.Error)
	}
	steps, _ := waiting.Trace["graph_steps"].([]map[string]any)
	byID := map[string]map[string]any{}
	for _, step := range steps {
		id, _ := step["node_id"].(string)
		byID[id] = step
	}
	waitError, _ := byID["wait"]["error"].(string)
	if byID["wait"]["status"] != wftypes.StatusError || !strings.Contains(waitError, `"tier.review"`) {
		t.Fatalf("wait step = %v, want it reported as a step that could not wait", byID["wait"])
	}
	if byID["out"]["status"] != wftypes.StatusSkipped {
		t.Fatalf("out = %v", byID["out"])
	}

	// When the wait step lets the context through, the output node answers.
	passing := s.executeLogicGraph(unitCompanyCtx(), "loyalty.calculate", waitRuleSource("multiplier > 5"), input)
	if passing.Output["multiplier"] != 9.0 {
		t.Fatalf("output = %v (error %q)", passing.Output, passing.Error)
	}
	steps, _ = passing.Trace["graph_steps"].([]map[string]any)
	for _, step := range steps {
		if step["status"] != wftypes.StatusCompleted {
			t.Fatalf("step %v did not complete", step)
		}
	}
}

// A graph that fails for any other reason still fails the evaluation.
func TestExecuteLogicGraph_AFailingStepStillFailsTheEvaluation(t *testing.T) {
	rev := publishedLogicRevision(t, "r1", "loyalty.calculate", workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{ID: "tiers", Name: "Tiers", Content: constantTableJDM(9, "gold")}},
	})
	s := newUnitServiceWithRevisions(rev)
	s.exec = NewExecutor(nodes.Default, nodes.Env{})
	src := waitRuleSource("this is not an expression (")

	resp := s.executeLogicGraph(unitCompanyCtx(), "loyalty.calculate", src, map[string]any{"amount": 100.0})
	if resp.Error == "" || resp.Output != nil {
		t.Fatalf("a broken wait step must fail the evaluation, got output %v error %q", resp.Output, resp.Error)
	}
}
