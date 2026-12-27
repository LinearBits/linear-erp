package workflow

import (
	"encoding/json"
	"slices"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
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
