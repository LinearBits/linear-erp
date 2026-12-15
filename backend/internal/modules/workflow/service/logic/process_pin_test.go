package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const approvalRoute = "approval.route"

// routeTable is an approval.route table that sends every request to the given
// approver, so a test can tell which version of the table a run read.
func routeTable(t *testing.T, approver string) []byte {
	t.Helper()
	return constantJDM(t, map[string]string{"auto_approve": "false", "primary_approver_role": `"` + approver + `"`})
}

// waitThenRouteGraph waits for the approval signal before it reads its
// decision table: logic-input → wait → decision table → logic-output. A run on
// it reads the table only after it has been parked.
func waitThenRouteGraph(tableID string) wftypes.WorkflowGraph {
	return wftypes.WorkflowGraph{
		Nodes: []wftypes.Node{
			{ID: "in", Type: "logic-input"},
			{ID: "wait", Type: waitSignalNodeType, Metadata: map[string]string{"signalName": "approval.decision"}},
			{ID: "route", Type: decisionTableNodeType, Metadata: map[string]string{"tableId": tableID}},
			{ID: "out", Type: "logic-output"},
		},
		Edges: []wftypes.Edge{
			edge("in", "payload", "wait", "context"),
			edge("wait", "context", "route", "input"),
			edge("route", "output", "out", "result"),
		},
	}
}

// graphTables is the decision-table loader of logic-graph runs.
type graphTables struct{ logic *Service }

func (g graphTables) DecisionTableJDM(ctx context.Context, ref string) ([]byte, error) {
	return g.logic.GraphTableJDM(ctx, ref)
}

// ruleProcessService is a process runner over the rule fake: the rule (drafts,
// revisions, templates) comes from the fake and runs are stored in repo.
func ruleProcessService(fake *ruleFake, repo *processRepoFake) *Service {
	s := fake.service()
	s.repo = repo
	s.hooks.WithTx = passthroughTx
	s.hooks.EnqueueAsyncProcessRun = func(context.Context, string) {}
	s.hooks.EnvForContext = func(context.Context) nodes.Env { return nodes.Env{DecisionTables: graphTables{logic: s}} }
	s.hooks.PrepareLogicGraphExecution = func(wf *wftypes.Workflow, _ string, input map[string]any) {
		for i := range wf.Nodes {
			switch node := &wf.Nodes[i]; node.Type {
			case "logic-input":
				node.Inputs = []wftypes.Parameter{{Name: "payload", Value: wftypes.Opaque{Value: input}}}
			case decisionTableNodeType:
				node.Inputs = []wftypes.Parameter{{Name: "tableId", Value: wftypes.Opaque{Value: node.Metadata["tableId"]}}}
			}
		}
	}
	return s
}

// startWaitingRun starts a run of the approval rule and checks that it is
// parked on the wait step.
func startWaitingRun(t *testing.T, s *Service) *LogicProcessRun {
	t.Helper()
	run, err := s.StartLogicProcess(authorCtx(), approvalRoute, StartLogicProcessRequest{Input: map[string]any{"amount": float64(900)}})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if run.Status != logicProcessStatusWaiting {
		t.Fatalf("the run must wait for its approval, got status %q error %q", run.Status, run.Error)
	}
	return run
}

// approve answers the wait step of a run and returns the approver its
// decision table then routed to.
func approve(t *testing.T, s *Service, run *LogicProcessRun) string {
	t.Helper()
	return routedTo(t, approveRun(t, s, run))
}

// routedTo returns the approver a finished run routed its request to.
func routedTo(t *testing.T, done *LogicProcessRun) string {
	t.Helper()
	if done.Status != logicProcessStatusCompleted {
		t.Fatalf("the run must finish after its approval, got status %q error %q", done.Status, done.Error)
	}
	var output map[string]any
	if err := json.Unmarshal(done.Output, &output); err != nil {
		t.Fatalf("run output %s: %v", done.Output, err)
	}
	approver, _ := output["primary_approver_role"].(string)
	return approver
}

// approveRun answers the wait step of a run and returns the run as it is then.
func approveRun(t *testing.T, s *Service, run *LogicProcessRun) *LogicProcessRun {
	t.Helper()
	done, err := s.SignalLogicProcess(authorCtx(), run.ID, SignalLogicProcessRequest{
		SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
	})
	if err != nil {
		t.Fatalf("signal: %v", err)
	}
	return done
}

// ranOn reads from a trace (of a run, or of its execution record) what the
// run says it ran: where its definition came from and which revision it was.
func ranOn(t *testing.T, trace json.RawMessage) (source, revisionID string) {
	t.Helper()
	var decoded struct {
		Source     string `json:"source"`
		RevisionID string `json:"revision_id"`
	}
	if err := json.Unmarshal(trace, &decoded); err != nil {
		t.Fatalf("trace %s: %v", trace, err)
	}
	return decoded.Source, decoded.RevisionID
}

// A run reads the decision tables of the revision it started on. Publishing a
// new revision while the run waits changes what the next run reads, not what
// this one resumes into, and the run and its execution record keep saying
// which revision decided.
func TestProcessRun_KeepsTheTablesOfTheRevisionItStartedOn(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(approvalRoute)
	ctx := authorCtx()
	table := fake.addDraftTable(ctx, approvalRoute, "Route", routeTable(t, "manager"))
	fake.setDraftGraph(ctx, approvalRoute, waitThenRouteGraph(table.ID))
	repo := newProcessRepoFake()
	s := ruleProcessService(fake, repo)
	published, err := s.Publish(ctx, approvalRoute, "v1")
	if err != nil {
		t.Fatalf("publish v1: %v", err)
	}

	waiting := startWaitingRun(t, s)
	pinned := repo.runs[waiting.ID].Checkpoint
	if pinned.RevisionID != published.Revision.ID {
		t.Fatalf("the run must record the revision it started on: got %q, want %q", pinned.RevisionID, published.Revision.ID)
	}
	if len(pinned.Tables) != 0 {
		t.Fatalf("tables of a revision are read from the revision, not copied onto the run: %v", pinned.Tables)
	}

	if source, revision := ranOn(t, waiting.Trace); source != wftypes.TemplateScopeCompany || revision != published.Revision.ID {
		t.Fatalf("a waiting run must say what it runs: source=%q revision=%q, want company / %q", source, revision, published.Revision.ID)
	}

	fake.editDraftTable(ctx, approvalRoute, table.ID, routeTable(t, "director"))
	republished, err := s.Publish(ctx, approvalRoute, "v2")
	if err != nil {
		t.Fatalf("publish v2: %v", err)
	}

	if got := approve(t, s, waiting); got != "manager" {
		t.Fatalf("the waiting run resumed into the republished table: routed to %q, want the manager of v1", got)
	}
	if len(repo.executions) != 1 {
		t.Fatalf("the finished run must be recorded once, got %d records", len(repo.executions))
	}
	if _, revision := ranOn(t, repo.executions[0].Trace); revision != published.Revision.ID {
		t.Fatalf("the execution record must name the revision that decided: got %q, want v1 %q (v2 is %q)",
			revision, published.Revision.ID, republished.Revision.ID)
	}

	later := approveRun(t, s, startWaitingRun(t, s))
	if _, revision := ranOn(t, later.Trace); revision != republished.Revision.ID {
		t.Fatalf("a run started after the republish runs v2: its trace names %q, want %q", revision, republished.Revision.ID)
	}
	if got := routedTo(t, later); got != "director" {
		t.Fatalf("a run started after the republish must read v2: routed to %q, want director", got)
	}
}

// A rule the company never published runs the inherited template. Its table
// is not a revision: the template can be replaced at any time, so the run
// keeps the copy it started with.
func TestProcessRun_KeepsTheInheritedTableItStartedOn(t *testing.T) {
	fake := newRuleFake(t)
	fake.templates[approvalRoute] = &workflowbundle.Bundle{
		Key:        approvalRoute,
		Provenance: wftypes.TemplateProvenance{Source: wftypes.TemplateScopePlatform},
		Graph:      waitThenRouteGraph(decisiontable.PlatformDefaultTableID),
		Tables: []decisiontable.DecisionTable{{
			ID: decisiontable.PlatformDefaultTableID, LogicKey: approvalRoute, Name: "Platform default", Content: routeTable(t, "manager"),
		}},
	}
	repo := newProcessRepoFake()
	s := ruleProcessService(fake, repo)

	waiting := startWaitingRun(t, s)
	pinned := repo.runs[waiting.ID].Checkpoint
	if pinned.RevisionID != "" || len(pinned.Tables) != 1 {
		t.Fatalf("a run on an inherited template has no revision and keeps a copy of its table: revision=%q tables=%d",
			pinned.RevisionID, len(pinned.Tables))
	}
	if source, revision := ranOn(t, waiting.Trace); source != wftypes.TemplateScopePlatform || revision != "" {
		t.Fatalf("a run on the platform template must say so: source=%q revision=%q", source, revision)
	}

	fake.templates[approvalRoute].Tables[0].Content = routeTable(t, "director")

	if got := approve(t, s, waiting); got != "manager" {
		t.Fatalf("the waiting run resumed into the replaced template table: routed to %q, want manager", got)
	}
	if got := approve(t, s, startWaitingRun(t, s)); got != "director" {
		t.Fatalf("a run started after the template changed must read the new table: routed to %q, want director", got)
	}
}

// A table the rule cannot give the run at start is not a reason to refuse the
// run: the step that names it may never be reached. The run keeps the reason,
// and a step that does reach the table fails with it, also when the table has
// been added while the run waited: that table is not what the run started on.
func TestProcessRun_ATableMissingAtStartStaysMissing(t *testing.T) {
	fake := newRuleFake(t)
	fake.templates[approvalRoute] = &workflowbundle.Bundle{
		Key:        approvalRoute,
		Provenance: wftypes.TemplateProvenance{Source: wftypes.TemplateScopePlatform},
		Graph:      waitThenRouteGraph(decisiontable.PlatformDefaultTableID),
	}
	repo := newProcessRepoFake()
	s := ruleProcessService(fake, repo)

	waiting := startWaitingRun(t, s)
	const missing = `logic "approval.route" has no template decision table`
	if got := repo.runs[waiting.ID].Checkpoint.UnavailableTables["tpl:"+approvalRoute]; got != missing {
		t.Fatalf("the run must keep why its table was unavailable: got %q, want %q", got, missing)
	}

	fake.templates[approvalRoute].Tables = []decisiontable.DecisionTable{{
		ID: decisiontable.PlatformDefaultTableID, LogicKey: approvalRoute, Name: "Platform default", Content: routeTable(t, "director"),
	}}

	done := approveRun(t, s, waiting)
	if done.Status != logicProcessStatusFailed || !strings.Contains(done.Error, missing) {
		t.Fatalf("the run resumed into a table added after it started: status=%q error=%q output=%s", done.Status, done.Error, done.Output)
	}
	if got := approve(t, s, startWaitingRun(t, s)); got != "director" {
		t.Fatalf("a run started after the table was added must read it: routed to %q, want director", got)
	}
}

// pickTable is a step that emits ref and the edge that delivers it to the
// tableId input of the "route" decision table of waitThenRouteGraph: what an
// author draws to make the table step evaluate something other than the table
// its settings name.
func pickTable(ref string) (wftypes.Node, wftypes.Edge) {
	return testNode("pick", testEmitNode, map[string]any{"emit": map[string]any{"output": ref}}),
		edge("pick", "output", "route", "tableId")
}

// A step evaluates the table its settings name. A published graph that hands
// the step a reference over an edge is refused when a run starts: the value on
// the edge would replace the table the run is bound to, here with the draft
// row, which changes without being published.
func TestStartLogicProcess_RefusesAGraphThatFeedsAStepItsTableOverAnEdge(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(approvalRoute)
	ctx := authorCtx()
	table := fake.addDraftTable(ctx, approvalRoute, "Route", routeTable(t, "manager"))
	graph := waitThenRouteGraph(table.ID)
	pick, wire := pickTable(draftTableRef + table.ID)
	graph.Nodes, graph.Edges = append(graph.Nodes, pick), append(graph.Edges, wire)
	fake.setDraftGraph(ctx, approvalRoute, graph)
	repo := newProcessRepoFake()
	s := ruleProcessService(fake, repo)
	// The fake skips the publish checks, so the graph reaches a revision.
	if _, err := s.Publish(ctx, approvalRoute, "v1"); err != nil {
		t.Fatalf("publish v1: %v", err)
	}

	run, err := s.StartLogicProcess(ctx, approvalRoute, StartLogicProcessRequest{Input: map[string]any{"amount": float64(900)}})

	if apperr.ToCode(err) != apperr.CodeValidation || run != nil {
		t.Fatalf("the start must be refused with a validation error, got run=%+v err=%v", run, err)
	}
	if message := apperr.ClientMessage(err); !strings.Contains(message, `"route"`) || !strings.Contains(message, `"pick"`) {
		t.Fatalf("the refusal must name the table step and the step wired into it, got %q", message)
	}
	if len(repo.runs) != 0 {
		t.Fatalf("a refused start must leave no run behind, got %d", len(repo.runs))
	}
}

// draftRows is the process repository with the draft-table read of the real
// store, which is where a draft reference of a logic-graph run ends up. It
// counts the reads.
type draftRows struct {
	*processRepoFake
	fake  *ruleFake
	reads int
}

func (r *draftRows) GetDecisionTableJDM(ctx context.Context, id string) ([]byte, error) {
	r.reads++
	return auditRepo{fake: r.fake}.GetDecisionTableJDM(ctx, id)
}

// Refusing the edge at start is the first line; a run is also held to its
// snapshot while it executes. A run already parked on a graph with such an
// edge is served no table it did not start on, whatever form the reference on
// the edge takes: the step fails instead of deciding with a table that was
// edited, replaced or republished while the run waited.
func TestProcessRun_AStepIsServedOnlyTheTablesTheRunStartedOn(t *testing.T) {
	tests := []struct {
		name string
		// wired builds the reference the edge delivers from the id of the
		// rule's table and the revision published while the run waited.
		wired func(tableID, laterRevisionID string) string
	}{
		{name: "the draft row of the rule's table", wired: func(tableID, _ string) string { return draftTableRef + tableID }},
		{name: "the inherited template table", wired: func(string, string) string { return inheritedTableRef + approvalRoute }},
		{name: "the stored table by its id", wired: func(tableID, _ string) string { return tableID }},
		{name: "the table of a later revision", wired: func(tableID, laterRevisionID string) string {
			return publishedTableRef + laterRevisionID + "/" + tableID
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newRuleFake(t)
			fake.setTemplate(approvalRoute)
			ctx := authorCtx()
			table := fake.addDraftTable(ctx, approvalRoute, "Route", routeTable(t, "manager"))
			fake.setDraftGraph(ctx, approvalRoute, waitThenRouteGraph(table.ID))
			repo := newProcessRepoFake()
			s := ruleProcessService(fake, repo)
			drafts := &draftRows{processRepoFake: repo, fake: fake}
			s.repo = drafts
			if _, err := s.Publish(ctx, approvalRoute, "v1"); err != nil {
				t.Fatalf("publish v1: %v", err)
			}
			waiting := startWaitingRun(t, s)

			// While the run waits the table moves on: v2 is published, and the
			// draft is then edited again without being published.
			fake.editDraftTable(ctx, approvalRoute, table.ID, routeTable(t, "director"))
			later, err := s.Publish(ctx, approvalRoute, "v2")
			if err != nil {
				t.Fatalf("publish v2: %v", err)
			}
			fake.editDraftTable(ctx, approvalRoute, table.ID, routeTable(t, "unpublished-edit"))

			// The graph the run is parked on has the edge: it was pinned
			// before such a graph was refused.
			wired := tt.wired(table.ID, later.Revision.ID)
			pick, wire := pickTable(wired)
			parked := repo.runs[waiting.ID]
			parked.Checkpoint.Nodes = append(parked.Checkpoint.Nodes, pick)
			parked.Checkpoint.Edges = append(parked.Checkpoint.Edges, wire)

			done := approveRun(t, s, waiting)

			const refused = "is not available to this run"
			if done.Status != logicProcessStatusFailed || !strings.Contains(done.Error, refused) || !strings.Contains(done.Error, wired) {
				t.Fatalf("the step must be refused the table %q, got status=%q error=%q output=%s", wired, done.Status, done.Error, done.Output)
			}
			if drafts.reads != 0 {
				t.Fatalf("a run must never read a draft row, got %d reads", drafts.reads)
			}
		})
	}
}

// Only a table the rule does not have is pinned as unavailable. A read that
// fails for another reason fails the start, because a run started without its
// tables could not be trusted to resume into them.
func TestPinTables_FailsTheStartOnABrokenRead(t *testing.T) {
	fake := newRuleFake(t)
	s := ruleProcessService(fake, newProcessRepoFake())
	src := &Source{Graph: waitThenRouteGraph("tpl:" + approvalRoute)}

	var pinned wftypes.ProcessRunCheckpoint
	if err := s.pinTables(authorCtx(), src, &pinned); err != nil || len(pinned.Tables) != 0 || len(pinned.UnavailableTables) != 1 {
		t.Fatalf("a missing template table must be pinned as unavailable: pinned=%+v err=%v", pinned, err)
	}

	broken := errors.New("template store unavailable")
	s.hooks.InheritedBundle = func(context.Context, string) (*workflowbundle.Bundle, error) { return nil, broken }
	pinned = wftypes.ProcessRunCheckpoint{}
	if err := s.pinTables(authorCtx(), src, &pinned); !errors.Is(err, broken) || !strings.Contains(err.Error(), `"route"`) {
		t.Fatalf("a failed read must fail the start and name the node, got %v", err)
	}
}

// A run is served the tables it started on and no other: its pinned copies,
// the reasons of the tables that were unavailable then, and the tables of its
// own revision. Any other reference is refused before the live loader sees it.
func TestPinnedTableLoader_ServesWhatTheRunStartedOn(t *testing.T) {
	const unpublished = `decision table "dt-unpublished" is not published`
	refused := func(ref string) string { return `decision table "` + ref + `" is not available to this run` }
	onRevision := wftypes.ProcessRunCheckpoint{
		RevisionID:        "r1",
		Tables:            map[string]json.RawMessage{"tpl:approval.route": json.RawMessage(`{"pinned":true}`)},
		UnavailableTables: map[string]string{"dt-unpublished": unpublished},
	}
	nothingPinned := wftypes.ProcessRunCheckpoint{RevisionID: "r1"}
	onTemplate := wftypes.ProcessRunCheckpoint{Tables: onRevision.Tables}
	tests := []struct {
		name   string
		pinned wftypes.ProcessRunCheckpoint
		ref    string
		// wantJDM is the document served; wantErr the error instead.
		wantJDM, wantErr string
		// live marks a reference the loader of logic-graph runs is asked for.
		live bool
	}{
		{name: "a pinned table comes from the snapshot", pinned: onRevision, ref: " tpl:approval.route ", wantJDM: `{"pinned":true}`},
		{name: "a table that was unavailable at start fails with that reason", pinned: onRevision, ref: "dt-unpublished", wantErr: unpublished},
		{name: "a table of the run's revision is read from the revision", pinned: onRevision, ref: "rev:r1/t1", wantJDM: `{"live":"rev:r1/t1"}`, live: true},
		{name: "a run with nothing pinned reads its revision too", pinned: nothingPinned, ref: "rev:r1/t1", wantJDM: `{"live":"rev:r1/t1"}`, live: true},
		{name: "a draft row", pinned: onRevision, ref: "draft:t1", wantErr: refused("draft:t1")},
		{name: "a draft row, for a run with nothing pinned", pinned: nothingPinned, ref: "draft:t1", wantErr: refused("draft:t1")},
		{name: "a template the run did not pin", pinned: onRevision, ref: "tpl:pos.session.close", wantErr: refused("tpl:pos.session.close")},
		{name: "a stored table the run did not pin", pinned: onRevision, ref: "dt-other", wantErr: refused("dt-other")},
		{name: "a table of another revision", pinned: onRevision, ref: "rev:r2/t1", wantErr: refused("rev:r2/t1")},
		{name: "a revision whose id only starts like the run's", pinned: onRevision, ref: "rev:r10/t1", wantErr: refused("rev:r10/t1")},
		{name: "a revision table, for a run that started on a template", pinned: onTemplate, ref: "rev:r1/t1", wantErr: refused("rev:r1/t1")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var asked []string
			live := graphTablesFunc(func(ref string) ([]byte, error) {
				asked = append(asked, ref)
				return []byte(`{"live":"` + ref + `"}`), nil
			})
			env := withPinnedTables(nodes.Env{DecisionTables: live}, tt.pinned)

			jdm, err := env.DecisionTables.DecisionTableJDM(context.Background(), tt.ref)

			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || jdm != nil {
					t.Fatalf("want the error %q and no document, got jdm=%s err=%v", tt.wantErr, jdm, err)
				}
			} else if err != nil || string(jdm) != tt.wantJDM {
				t.Fatalf("want %s, got jdm=%s err=%v", tt.wantJDM, jdm, err)
			}
			if tt.live != (len(asked) == 1) {
				t.Fatalf("the live loader must be asked only for a table of the run's revision; it was asked for %v", asked)
			}
		})
	}

	alone := withPinnedTables(nodes.Env{}, onRevision)
	if _, err := alone.DecisionTables.DecisionTableJDM(context.Background(), "rev:r1/t1"); err == nil {
		t.Fatal("a reference nobody can load must be an error")
	}
}

type graphTablesFunc func(ref string) ([]byte, error)

func (f graphTablesFunc) DecisionTableJDM(_ context.Context, ref string) ([]byte, error) {
	return f(ref)
}
