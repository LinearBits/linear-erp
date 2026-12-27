package workflow

import (
	"encoding/json"
	"slices"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

func TestRegisterLogicRunner(t *testing.T) {
	svc := newUnitService()
	registerLogicRunner(svc)
	t.Cleanup(func() { runner.Register(nil) })

	if !runner.Available() {
		t.Fatal("expected logic runner registered after workflow wire")
	}
}

// A module asks before it gathers facts for a rule of the company's own. The
// platform's example is not one, and neither is a rule that is turned off.
func TestARuleIsTheCompanysOwn(t *testing.T) {
	const key = "loyalty.calculate"
	rulesOn(t)
	published := publishedLogicRevision(t, "r1", key, workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{{ID: "tiers", Name: "Tiers", Content: constantTableJDM(3, "gold")}},
	})
	own, _ := draftRowService(nodes.Env{}, nil, published)
	example, _ := draftRowService(nodes.Env{}, nil)
	ask := func(svc *Service) (bool, []string) {
		t.Helper()
		registerLogicRunner(svc)
		t.Cleanup(func() { runner.Register(nil) })
		is, err := runner.Own(unitCompanyCtx(), key)
		if err != nil {
			t.Fatal(err)
		}
		texts, err := runner.OwnTexts(unitCompanyCtx(), key)
		if err != nil {
			t.Fatal(err)
		}
		return is, texts
	}

	if is, texts := ask(own); !is || !slices.Contains(texts, "gold") {
		t.Fatalf("the company's rule: own %v, texts %v", is, texts)
	}
	if is, texts := ask(example); is || len(texts) != 0 {
		t.Fatalf("no rule of its own: own %v, texts %v", is, texts)
	}
	features.RegisterCompanyFlags(flagsOff{features.LogicKeyFeatureFlag(key): true})
	if is, texts := ask(own); is || len(texts) != 0 {
		t.Fatalf("a rule that is off: own %v, texts %v", is, texts)
	}
}

func TestTextsOfARule(t *testing.T) {
	table := `{"nodes":[{"id":"t","type":"decisionTableNode","name":"Routes","content":{
		"inputs":[{"id":"i1","field":"entity_type"},{"id":"i2","field":"amount"}],
		"outputs":[{"id":"o1","field":"primary_approver_role"}],
		"rules":[{"_id":"1","i1":"\"timesheet\", 'leave_request'","i2":"> 40","o1":"\"supervisor\""}]}}],"edges":[]}`
	live := &logicsvc.Source{
		Tables: []workflowbundle.RevisionTable{{Name: "Routes", Content: json.RawMessage(table)}},
		Graph: wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "if", Data: map[string]any{
			"conditions": []any{map[string]any{"field": "entity_type", "value": "budget"}, "entity_type == 'journal_entry'"},
		}}}},
	}
	texts, err := textsOf(live)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"timesheet", "leave_request", "supervisor", "budget", "journal_entry"} {
		if !slices.Contains(texts, want) {
			t.Errorf("%q is not among the texts %v", want, texts)
		}
	}
	if slices.Contains(texts, "stock_count") {
		t.Error("a text nobody wrote")
	}
}
