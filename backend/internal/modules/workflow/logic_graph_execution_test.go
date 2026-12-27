package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// liveRevisions is a revision store that holds published logic revisions of
// one company, keyed by logic key.
type liveRevisions struct {
	logicsvc.RevisionStore
	byKey map[string]*coderevision.Revision
}

func (r liveRevisions) GetScoped(_ context.Context, id string) (*coderevision.Revision, error) {
	for _, rev := range r.byKey {
		if rev.ID == id {
			return rev, nil
		}
	}
	return nil, apperr.NotFoundMsg("code revision not found")
}

func (r liveRevisions) PublishedRef(_ context.Context, _, logicKey string) (coderevision.PublishedRef, bool, error) {
	rev, ok := r.byKey[logicKey]
	if !ok {
		return coderevision.PublishedRef{}, false, nil
	}
	return coderevision.PublishedRef{ID: rev.ID, RevisionNumber: rev.RevisionNumber}, true, nil
}

func (r liveRevisions) ListPublishedRefs(context.Context, string) (map[string]coderevision.PublishedRef, error) {
	refs := make(map[string]coderevision.PublishedRef, len(r.byKey))
	for logicKey, rev := range r.byKey {
		refs[logicKey] = coderevision.PublishedRef{ID: rev.ID, RevisionNumber: rev.RevisionNumber}
	}
	return refs, nil
}

func (liveRevisions) PendingRevisionID(context.Context, string, string) (string, error) {
	return "", nil
}

const (
	unitTenant  = "tenant-1"
	unitCompany = "company-1"
)

func unitCompanyCtx() context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: unitTenant, CompanyID: unitCompany, UserID: "u1"})
}

// publishedLogicRevision is a live revision of logicKey for the unit company.
func publishedLogicRevision(t *testing.T, id, logicKey string, content workflowbundle.RevisionContent) *coderevision.Revision {
	t.Helper()
	raw, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	return &coderevision.Revision{
		ID: id, TenantID: unitTenant, CompanyID: unitCompany, ScopeLevel: coderevision.ScopeCompany,
		ResourceType: coderevision.ResourceLogic, ResourceID: logicKey, RevisionNumber: 1,
		Content: raw, Status: coderevision.StatusPublished,
	}
}

// newUnitServiceWithRevisions is newUnitService whose logic rules have the
// given live revisions; everything else is the empty database.
func newUnitServiceWithRevisions(revisions ...*coderevision.Revision) *Service {
	s := newUnitService()
	store := liveRevisions{byKey: map[string]*coderevision.Revision{}}
	for _, rev := range revisions {
		store.byKey[rev.ResourceID] = rev
	}
	hooks := newLogicHooks(s)
	hooks.Revisions = store
	s.logic = logicsvc.NewService(logicRepoAdapter{repo: s.repo}, hooks)
	return s
}

// constantTableJDM is a decision table whose single catch-all row answers
// multiplier and tier.
func constantTableJDM(multiplier int, tier string) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{
		"nodes": [
			{"id": "in", "type": "inputNode", "name": "Request", "position": {"x": 0, "y": 0}},
			{"id": "table", "type": "decisionTableNode", "name": "Rules", "position": {"x": 200, "y": 0}, "content": {
				"hitPolicy": "first",
				"inputs": [{"id": "i1", "field": "amount", "name": "amount", "type": "expression"}],
				"outputs": [
					{"id": "o1", "field": "multiplier", "name": "multiplier", "type": "expression"},
					{"id": "o2", "field": "tier", "name": "tier", "type": "expression"}
				],
				"rules": [{"_id": "r1", "i1": "", "o1": "%d", "o2": "\"%s\""}]
			}},
			{"id": "out", "type": "outputNode", "name": "Response", "position": {"x": 400, "y": 0}}
		],
		"edges": [
			{"id": "e1", "type": "edge", "sourceId": "in", "targetId": "table"},
			{"id": "e2", "type": "edge", "sourceId": "table", "targetId": "out"}
		]
	}`, multiplier, tier))
}

// TestExecuteLogicGraph_EachDecisionTableNodeLoadsItsOwnTable runs a graph
// through the real executor, decision-table node and logic-graph loader: the
// two nodes reference different tables of one revision and each must evaluate
// its own.
func TestExecuteLogicGraph_EachDecisionTableNodeLoadsItsOwnTable(t *testing.T) {
	rev := publishedLogicRevision(t, "r1", "loyalty.calculate", workflowbundle.RevisionContent{
		Tables: []workflowbundle.RevisionTable{
			{ID: "tiers", Name: "Tiers", Content: constantTableJDM(2, "first")},
			{ID: "second", Name: "Second", Content: constantTableJDM(9, "second")},
		},
	})
	s := newUnitServiceWithRevisions(rev)
	s.exec = NewExecutor(nodes.Default, nodes.Env{})
	src := &logicsvc.Source{Graph: wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			{ID: "in", Type: "logic-input"},
			{ID: "first", Type: "decision-table", Metadata: map[string]string{"tableId": "rev:r1/tiers"}},
			{ID: "second", Type: "decision-table", Metadata: map[string]string{"tableId": "rev:r1/second"}},
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			{Source: "in", Target: "first", SourceOutput: "payload", TargetInput: "input"},
			{Source: "first", Target: "second", SourceOutput: "context", TargetInput: "input"},
			{Source: "second", Target: "out", SourceOutput: "context", TargetInput: "result"},
		},
	}}

	resp := s.executeLogicGraph(unitCompanyCtx(), "loyalty.calculate", src, map[string]any{"amount": 100.0, "customer_tier": "gold"})

	tierOf := func(nodeID string) any {
		steps, _ := resp.Trace["graph_steps"].([]map[string]any)
		for _, step := range steps {
			if step["node_id"] != nodeID {
				continue
			}
			changed, _ := step["changed"].([]plogic.FieldChange)
			for _, change := range changed {
				if change.Field == "tier" {
					return change.After
				}
			}
		}
		return nil
	}
	if tierOf("first") != "first" || tierOf("second") != "second" {
		t.Fatalf("each node must evaluate the table it references, got first=%v second=%v (error %q)",
			tierOf("first"), tierOf("second"), resp.Error)
	}
	if resp.Output["multiplier"] != 9.0 {
		t.Fatalf("expected the last table's result to reach the graph output, got %v (error %q)", resp.Output, resp.Error)
	}
}

// draftTableRepo is a logic repository with one draft decision table.
type draftTableRepo struct {
	logicsvc.Repository
	id    string
	jdm   []byte
	reads int
}

func (r *draftTableRepo) GetDecisionTableJDM(_ context.Context, id string) ([]byte, error) {
	r.reads++
	if id != r.id {
		return nil, errNotFound
	}
	return r.jdm, nil
}

// TestDecisionTableNode_ResolvedReferencesWorkOnlyInLogicGraphRuns runs the
// real decision-table node against both environments. The table id of an
// automation workflow node is user input: "draft:<id>" must not make it
// evaluate a table that was never published.
func TestDecisionTableNode_ResolvedReferencesWorkOnlyInLogicGraphRuns(t *testing.T) {
	s := newUnitService()
	s.exec = NewExecutor(nodes.Default, nodes.Env{})
	drafts := &draftTableRepo{id: "t1", jdm: constantTableJDM(5, "draft")}
	s.logic = logicsvc.NewService(drafts, newLogicHooks(s))
	ctx := unitCompanyCtx()

	evaluate := func(env nodes.Env) nodes.NodeResult {
		node, ok := nodes.Default.Create("decision-table")
		if !ok {
			t.Fatal("decision-table node is not registered")
		}
		res, err := node.Execute(nodes.NodeContext{
			Inputs: map[string]any{"input": map[string]any{"amount": 1.0}, "tableId": "draft:t1"},
			Env:    env,
			Ctx:    ctx,
		})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// The environment of automation workflows, as NewService builds it.
	workflow := evaluate(nodes.Env{DecisionTables: s})
	if workflow.Error == "" || !strings.Contains(workflow.Error, "not a table id") || workflow.Outputs != nil {
		t.Fatalf("an automation workflow must be refused a draft reference, got outputs=%v error=%q", workflow.Outputs, workflow.Error)
	}
	if drafts.reads != 0 {
		t.Fatalf("the draft table must not even be read for an automation workflow, got %d reads", drafts.reads)
	}

	graph := evaluate(s.logicGraphEnv(ctx))
	result, _ := graph.Outputs["output"].(map[string]any)
	if graph.Error != "" || result["tier"] != "draft" {
		t.Fatalf("a logic-graph run evaluates the draft table its source resolved, got outputs=%v error=%q", graph.Outputs, graph.Error)
	}
}

func TestGraphSaveBase(t *testing.T) {
	version := func(v string) *string { return &v }
	tests := []struct {
		name         string
		requested    *string
		materialized bool
		want         *string
	}{
		{name: "no version requested saves unconditionally", want: nil},
		{name: "a version is checked as sent", requested: version("abc"), want: version("abc")},
		{name: "based on no draft, and none existed before this request", requested: version(""), materialized: true, want: nil},
		{name: "based on no draft, but a draft existed", requested: version(""), want: version("")},
		{name: "based on a draft that this request had to recreate", requested: version("abc"), materialized: true, want: version("abc")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := graphSaveBase(tt.requested, tt.materialized)
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Fatalf("graphSaveBase = %v, want %v", got, tt.want)
			}
		})
	}
}
