package workflow

import (
	"context"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
)

// A workflow's business-rule step decides with what production runs: the
// company's published revision, never the draft, and reports which revision
// decided and the rows that matched.
func TestRunBusinessRule_DecidesThePublishedRule(t *testing.T) {
	rulesOn(t)
	rev := publishedLogicRevision(t, "r1", "loyalty.calculate", workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{ID: "tiers", Name: "Tiers", Content: constantTableJDM(3, "published")}},
	})
	s, drafts := draftRowService(nodes.Env{}, nil, rev)

	decision, err := s.RunBusinessRule(unitCompanyCtx(), "loyalty.calculate", loyaltyOrder)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Error != "" || decision.Output["tier"] != "published" {
		t.Fatalf("decision = %+v", decision)
	}
	if decision.Source != "company" || decision.Revision != 1 {
		t.Fatalf("decided by %q revision %d", decision.Source, decision.Revision)
	}
	if decision.Path == nil {
		t.Fatal("a table rule records the rows that matched")
	}
	if drafts.reads != 0 {
		t.Fatalf("a workflow step must not read the draft, got %d reads", drafts.reads)
	}
}

func TestRunBusinessRule_RefusesAKeyThatIsNoRule(t *testing.T) {
	s, _ := draftRowService(nodes.Env{}, nil)
	_, err := s.RunBusinessRule(unitCompanyCtx(), "sales.not_a_rule", map[string]any{})
	if apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("want a bad request, got %v", err)
	}
}

// A rule never decides another rule, so a business-rule step inside a rule's
// graph cannot call itself.
func TestLogicGraphEnv_HasNoBusinessRules(t *testing.T) {
	s, _ := draftRowService(nodes.Env{}, nil)
	s.exec = NewExecutor(nodes.Default, nodes.Env{Rules: s})
	if env := s.logicGraphEnv(unitCompanyCtx()); env.Rules != nil {
		t.Fatal("logic graphs must not run business rules")
	}
}

// A graph rule reports the rows its tables matched as well: each table step
// is named for the graph step that ran it.
func TestRunBusinessRule_AGraphRuleRecordsItsDecisionPath(t *testing.T) {
	rulesOn(t)
	rev := publishedLogicRevision(t, "r1", "loyalty.calculate", workflowbundle.RevisionContent{
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				{ID: "in", Type: "logic-input"},
				{ID: "tiers", Name: "Tiers", Type: "decision-table", Metadata: map[string]string{"tableId": "tiers"}},
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{
				{Source: "in", Target: "tiers", SourceOutput: "payload", TargetInput: "input"},
				{Source: "tiers", Target: "out", SourceOutput: "context", TargetInput: "result"},
			},
		},
		Tables: []workflowbundle.RevisionTable{{ID: "tiers", Name: "Tiers", Content: constantTableJDM(3, "published")}},
	})
	s, _ := draftRowService(nodes.Env{}, nil, rev)

	decision, err := s.RunBusinessRule(unitCompanyCtx(), "loyalty.calculate", loyaltyOrder)
	if err != nil {
		t.Fatal(err)
	}
	path, ok := decision.Path.([]logicsvc.DecisionPathStep)
	if !ok || len(path) != 1 {
		t.Fatalf("want the one table step, got %#v (error %q)", decision.Path, decision.Error)
	}
	step := path[0]
	if step.NodeID != "tiers/table" || step.Name != "Tiers · Rules" || len(step.MatchedRules) != 1 || step.MatchedRules[0] != "r1" {
		t.Fatalf("step = %+v", step)
	}
}

type fixedRule struct{ output map[string]any }

func (f fixedRule) RunBusinessRule(context.Context, string, map[string]any) (nodes.BusinessRuleDecision, error) {
	return nodes.BusinessRuleDecision{Output: f.output, Source: "company", Revision: 2}, nil
}

// A workflow branches on a rule's decision the way the designer's hint says:
// a condition whose expression reads the rule step's output through a
// template.
func TestBusinessRuleStep_AConditionBranchesOnTheDecision(t *testing.T) {
	for _, approved := range []bool{true, false} {
		env := nodes.Env{Rules: fixedRule{output: map[string]any{"approved": approved}}}
		wf := &wftypes.Workflow{
			ID: "wf-rule", Name: "Credit hold",
			Nodes: []wftypes.Node{
				{ID: "check", Type: "business-rule", Inputs: []wftypes.Parameter{
					{Name: "ruleKey", Value: "sales.credit_check"},
					{Name: "input", Value: map[string]any{"amount": 9000}},
				}},
				{ID: "gate", Type: "erp-condition", Inputs: []wftypes.Parameter{
					{Name: "cel_expression", Value: `{{ node["check"].outputs.output.approved == true }}`},
				}},
				{ID: "release", Type: "erp-condition", Inputs: []wftypes.Parameter{{Name: "cel_expression", Value: "true"}}},
				{ID: "hold", Type: "erp-condition", Inputs: []wftypes.Parameter{{Name: "cel_expression", Value: "true"}}},
			},
			Edges: []wftypes.Edge{
				{ID: "e1", Source: "check", Target: "gate"},
				{ID: "e2", Source: "gate", Target: "release", SourceOutput: "true"},
				{ID: "e3", Source: "gate", Target: "hold", SourceOutput: "false"},
			},
		}
		exec, err := NewExecutor(nodes.Default, env).ExecuteWithEnv(unitCompanyCtx(), wf, env)
		if err != nil {
			t.Fatal(err)
		}
		status := map[string]string{}
		for _, ne := range exec.NodeExecutions {
			status[ne.NodeID] = ne.Status
		}
		taken, skipped := "release", "hold"
		if !approved {
			taken, skipped = skipped, taken
		}
		if exec.Status != wftypes.StatusCompleted || status[taken] != wftypes.StatusCompleted || status[skipped] != wftypes.StatusSkipped {
			t.Fatalf("approved=%v: statuses %v (run %q: %s)", approved, status, exec.Status, exec.Error)
		}
	}
}

// flagsOff is a company that switched off the flags it names and has every
// other one on.
type flagsOff map[string]bool

func (f flagsOff) IsEnabled(_ context.Context, flag string) bool { return !f[flag] }

// rulesOn has the company switch every rule on (loyalty is off by default).
func rulesOn(t *testing.T) {
	t.Helper()
	features.RegisterCompanyFlags(flagsOff{})
	t.Cleanup(func() { features.RegisterCompanyFlags(nil) })
}

// The step decides only what the ERP would: never a rule the company switched
// off, and never a process, which runs through its own steps and waits.
func TestRunBusinessRule_RefusesSwitchedOffRulesAndProcesses(t *testing.T) {
	s, _ := draftRowService(nodes.Env{}, nil)
	if _, err := s.RunBusinessRule(unitCompanyCtx(), "approval.route", map[string]any{}); apperr.ToCode(err) != apperr.CodeBadRequest {
		t.Fatalf("a process must be refused, got %v", err)
	}

	features.RegisterCompanyFlags(flagsOff{features.LogicKeyFeatureFlag("loyalty.calculate"): true})
	t.Cleanup(func() { features.RegisterCompanyFlags(nil) })
	_, err := s.RunBusinessRule(unitCompanyCtx(), "loyalty.calculate", loyaltyOrder)
	if apperr.ToCode(err) != apperr.CodeValidation || !strings.Contains(apperr.ClientMessage(err), "switched off") {
		t.Fatalf("a switched-off rule must be refused, got %v", err)
	}
}
