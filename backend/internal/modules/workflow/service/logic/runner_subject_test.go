package logic

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

func (f *ruleFake) lastAudit() *LogicExecution {
	f.t.Helper()
	if len(f.audits) == 0 {
		f.t.Fatal("no decision was kept")
	}
	return f.audits[len(f.audits)-1]
}

// A decision is kept with the record it is about: the one the caller hands
// over, else the one whoever asks decides about, else the one the rule is told.
func TestExecuteLogic_KeepsADecisionWithItsRecord(t *testing.T) {
	for _, name := range []string{"Customer", "Invoice"} {
		entityregistry.Register(entityregistry.EntityDefinition{Name: name, TableName: name})
	}
	fake, s, _ := publishedCreditRule(t)
	customer := map[string]any{"customer_id": "c-1"}
	for name, tc := range map[string]struct {
		ctx   context.Context
		about RecordRef
		input map[string]any
		want  RecordRef
	}{
		"the rule is told":           {ctx: authorCtx(), input: customer, want: RecordRef{Entity: "Customer", ID: "c-1"}},
		"whoever asks decides about": {ctx: runner.ForRecord(authorCtx(), "invoice", "inv-1"), input: customer, want: RecordRef{Entity: "Invoice", ID: "inv-1"}},
		"the caller hands over": {
			ctx: runner.ForRecord(authorCtx(), "Invoice", "inv-1"), about: RecordRef{Entity: "SalesOrder", ID: "so-1"}, input: customer,
			want: RecordRef{Entity: "SalesOrder", ID: "so-1"},
		},
		"somebody only asks":  {ctx: runner.OnlyAsking(runner.ForRecord(authorCtx(), "Invoice", "inv-1")), input: customer},
		"nothing is named":    {ctx: authorCtx(), input: map[string]any{"order_total": 5.0}},
		"a record without id": {ctx: runner.ForRecord(authorCtx(), "Invoice", ""), input: map[string]any{}},
	} {
		if _, err := s.ExecuteLogic(tc.ctx, creditCheck, ExecuteLogicRequest{Input: tc.input, About: tc.about, RequirePublished: true}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := fake.lastAudit(); got.EntityType != tc.want.Entity || got.EntityID != tc.want.ID {
			t.Errorf("%s: kept with %s %q, want %+v", name, got.EntityType, got.EntityID, tc.want)
		}
	}
}

// Nobody acts on the ERP's own version of a rule that is only an example, so
// the record does not show what it said. The company's version counts.
func TestExecuteLogic_AnExampleDecidesAboutNoRecord(t *testing.T) {
	const tierPolicy = "memberships.tier_policy"
	fake := newRuleFake(t)
	fake.setTemplate(tierPolicy)
	s := fake.service()
	ctx := runner.ForRecord(authorCtx(), "Customer", "c-1")
	ask := func() *LogicExecution {
		t.Helper()
		if _, err := s.ExecuteLogic(ctx, tierPolicy, ExecuteLogicRequest{Input: map[string]any{"points_balance": 5000.0}, RequirePublished: true}); err != nil {
			t.Fatal(err)
		}
		return fake.lastAudit()
	}
	if got := ask(); got.EntityID != "" || got.Status != logicStatusOK {
		t.Errorf("the example is kept as %+v, want a decision about no record", got)
	}
	fake.addDraftTable(ctx, tierPolicy, "Tiers", constantJDM(t, map[string]string{"qualified_tier": `"gold"`, "discount_pct": "5", "renewal_allowed": "true"}))
	if _, err := s.Publish(ctx, tierPolicy, "v1"); err != nil {
		t.Fatal(err)
	}
	if got := ask(); got.EntityType != "Customer" || got.EntityID != "c-1" {
		t.Errorf("the company's rule is kept with %s %q, want the customer", got.EntityType, got.EntityID)
	}
}

func TestExecuteLogic_TryingADraftIsNotKept(t *testing.T) {
	fake, s, _ := publishedCreditRule(t)
	kept := len(fake.audits)
	wantReason(t, "simulate", simulate(t, s, authorCtx(), creditCheck), "v1")
	if len(fake.audits) != kept {
		t.Errorf("trying a draft was kept as %+v", fake.lastAudit())
	}
}

func TestExecuteLogic_KeepsWhoAsked(t *testing.T) {
	fake, s, _ := publishedCreditRule(t)
	run := nodes.WithRun(authorCtx(), nodes.Run{ID: "run-7", WorkflowID: "wf-3"})
	for name, tc := range map[string]struct {
		ctx  context.Context
		want *wftypes.AskedBy
	}{
		"a person":              {authorCtx(), &wftypes.AskedBy{UserID: "author"}},
		"the run of a workflow": {run, &wftypes.AskedBy{UserID: "author", WorkflowID: "wf-3", RunID: "run-7"}},
		"nobody":                {userCtx(fakeCompany, ""), nil},
	} {
		resp := production(t, s, tc.ctx, creditCheck)
		if _, told := resp.Trace[askedByKey]; told {
			t.Errorf("%s: the answer says who asked", name)
		}
		stored := *fake.lastAudit()
		stored.AskedBy = nil
		got := readAskedBy([]LogicExecution{stored})[0].AskedBy
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("%s: kept as asked by %+v, want %+v", name, got, tc.want)
		}
	}
	if got := readAskedBy([]LogicExecution{{Trace: json.RawMessage(`{"steps":[]}`)}, {}}); got[0].AskedBy != nil || got[1].AskedBy != nil {
		t.Errorf("runs from before say they were asked by %+v and %+v", got[0].AskedBy, got[1].AskedBy)
	}
}

// What a rule decided is known once its run begins to wait for an approver,
// and is kept then: the record shows who it was sent to, not only that somebody
// answered days later. The end of the run is not a second decision.
func TestProcessRun_ItsDecisionIsKeptWhenItBeginsToWait(t *testing.T) {
	entityregistry.Register(entityregistry.EntityDefinition{Name: "PurchaseOrder", TableName: "purchase_orders"})
	fake := newRuleFake(t)
	fake.setTemplate(approvalRoute)
	ctx := authorCtx()
	table := fake.addDraftTable(ctx, approvalRoute, "Route", routeTable(t, "manager"))
	fake.setDraftGraph(ctx, approvalRoute, wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			{ID: "in", Type: "logic-input"},
			{ID: "route", Type: decisionTableNodeType, Metadata: map[string]string{"tableId": table.ID}},
			{ID: "wait", Type: waitSignalNodeType, Metadata: map[string]string{"signalName": "approval.decision"}},
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			edge("in", "payload", "route", "input"),
			edge("route", "context", "wait", "context"),
			edge("wait", "result", "out", "result"),
		},
	})
	repo := newProcessRepoFake()
	s := ruleProcessService(fake, repo)
	if _, err := s.Publish(ctx, approvalRoute, "v1"); err != nil {
		t.Fatal(err)
	}

	waiting, err := s.StartLogicProcess(ctx, approvalRoute, StartLogicProcessRequest{
		Input: map[string]any{"amount": 900.0, "entity_type": "purchase_order", "entity_id": "po-1"},
	})
	if err != nil || waiting.Status != logicProcessStatusWaiting {
		t.Fatalf("run = %+v, %v, want it to wait", waiting, err)
	}
	if len(repo.executions) != 1 {
		t.Fatalf("%d decisions are kept while the run waits, want the one it made", len(repo.executions))
	}
	kept := repo.executions[0]
	var output struct {
		Approver string `json:"primary_approver_role"`
	}
	if err := json.Unmarshal(kept.Output, &output); err != nil || output.Approver != "manager" || kept.Status != logicStatusOK {
		t.Errorf("kept %s as %s, want the approver", kept.Output, kept.Status)
	}
	if kept.EntityType != "PurchaseOrder" || kept.EntityID != "po-1" || kept.AskedBy == nil || kept.AskedBy.UserID != "author" {
		t.Errorf("kept with %s %q, asked by %+v, want the order and who sent it", kept.EntityType, kept.EntityID, kept.AskedBy)
	}

	done, err := s.SignalLogicProcess(reviewerCtx(), waiting.ID, SignalLogicProcessRequest{
		SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
	})
	if err != nil || done.Status != logicProcessStatusCompleted {
		t.Fatalf("run = %+v, %v, want it finished", done, err)
	}
	if len(repo.executions) != 1 {
		t.Errorf("%d decisions are kept once somebody answered, want the one", len(repo.executions))
	}
}
