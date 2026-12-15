package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// tablesNotPublished is liveRevisions for a company none of whose revisions
// holds the table a node names by its plain id.
type tablesNotPublished struct{ liveRevisions }

func (tablesNotPublished) FindPublishedContaining(context.Context, string, json.RawMessage) (coderevision.PublishedRef, bool, error) {
	return coderevision.PublishedRef{}, false, nil
}

// draftRowService is the unit service on the real executor (whose nodes run in
// env), with one draft decision table "t1" in its store and the given
// production sources: live revisions, and the template a rule without one
// inherits. The returned repository counts how often the draft row is read.
func draftRowService(env nodes.Env, inherited *workflowbundle.Bundle, revisions ...*coderevision.Revision) (*Service, *draftTableRepo) {
	s := newUnitService()
	s.exec = NewExecutor(nodes.Default, env)
	store := liveRevisions{byKey: map[string]*coderevision.Revision{}}
	for _, rev := range revisions {
		store.byKey[rev.ResourceID] = rev
	}
	hooks := newLogicHooks(s)
	hooks.Revisions = tablesNotPublished{store}
	if inherited != nil {
		hooks.InheritedBundle = func(context.Context, string) (*workflowbundle.Bundle, error) { return inherited, nil }
	}
	drafts := &draftTableRepo{Repository: logicRepoAdapter{repo: s.repo}, id: "t1", jdm: constantTableJDM(5, "draft")}
	s.logic = logicsvc.NewService(drafts, hooks)
	return s, drafts
}

var loyaltyOrder = map[string]any{"amount": 100.0, "customer_tier": "gold", "customer_id": "c1"}

// A published rule answers with the tables of its revision. A graph whose
// decision table is handed its reference over an edge would evaluate whatever
// the step before it produced: here the company's draft row, which changes
// without a publish. Through the real executor and decision-table node, such a
// rule is refused before anything runs and the draft row is never read.
func TestExecuteLogic_APublishedRuleIsNotFedItsTableOverAnEdge(t *testing.T) {
	rev := publishedLogicRevision(t, "r1", "loyalty.calculate", workflowbundle.RevisionContent{
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				{ID: "in", Type: "logic-input"},
				{ID: "pick", Type: "cel-expression", Inputs: []wftypes.Parameter{{Name: "expression", Value: `"draft:t1"`}}},
				{ID: "tiers", Type: "decision-table", Metadata: map[string]string{"tableId": "tiers"}},
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{
				{Source: "in", Target: "pick", SourceOutput: "payload", TargetInput: "input"},
				{Source: "in", Target: "tiers", SourceOutput: "payload", TargetInput: "input"},
				{Source: "pick", Target: "tiers", SourceOutput: "output", TargetInput: "tableId"},
				{Source: "tiers", Target: "out", SourceOutput: "context", TargetInput: "result"},
			},
		},
		Tables: []workflowbundle.RevisionTable{{ID: "tiers", Name: "Tiers", Content: constantTableJDM(2, "published")}},
	})
	s, drafts := draftRowService(nodes.Env{}, nil, rev)

	resp, err := s.ExecuteLogic(unitCompanyCtx(), "loyalty.calculate", ExecuteLogicRequest{Input: loyaltyOrder, RequirePublished: true})

	if apperr.ToCode(err) != apperr.CodeValidation || resp != nil {
		t.Fatalf("want a validation error and no answer, got resp=%+v err=%v", resp, err)
	}
	if message := apperr.ClientMessage(err); !strings.Contains(message, `"tiers"`) || !strings.Contains(message, `"pick"`) {
		t.Fatalf("the refusal must name the table node and the node wired into it, got %q", message)
	}
	if drafts.reads != 0 {
		t.Fatalf("production must not read a draft row, got %d reads", drafts.reads)
	}
}

// The table id of a node is an id, not something the author configured for the
// run: a {{ }} template inside it is never evaluated. Evaluated, the id of an
// inherited graph (which is bound as it is stored) could turn into a draft
// reference and make production answer with an unpublished table.
func TestExecuteLogic_ATableIDIsNeverReadAsATemplate(t *testing.T) {
	const templated = `{{ "draft:t1" }}`
	inherited := &workflowbundle.Bundle{
		Key:        "loyalty.calculate",
		Provenance: wftypes.TemplateProvenance{Source: wftypes.TemplateScopeTenant},
		Graph: wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				{ID: "in", Type: "logic-input"},
				{ID: "tiers", Type: "decision-table", Metadata: map[string]string{"tableId": templated}},
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{
				{Source: "in", Target: "tiers", SourceOutput: "payload", TargetInput: "input"},
				{Source: "tiers", Target: "out", SourceOutput: "context", TargetInput: "result"},
			},
		},
	}
	s, drafts := draftRowService(nodes.Env{}, inherited)

	resp, err := s.ExecuteLogic(unitCompanyCtx(), "loyalty.calculate", ExecuteLogicRequest{Input: loyaltyOrder, RequirePublished: true})

	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !strings.Contains(resp.Error, "is not published") || len(resp.Output) != 0 {
		t.Fatalf("the node must look for a table with that literal id and find none, got output=%v error=%q", resp.Output, resp.Error)
	}
	if drafts.reads != 0 {
		t.Fatalf("production must not read a draft row, got %d reads", drafts.reads)
	}
}
