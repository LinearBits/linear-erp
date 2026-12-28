package logic

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"
	"time"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	_ "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/logic"
	decisiontable "github.com/LinearBits/linear-erp/internal/modules/workflow/service/decision_table"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var errProcessRunNotFound = errors.New("not found")

type processRepoFake struct {
	runs             map[string]*ProcessRunRecord
	findErr          error
	created          []*ProcessRunRecord
	updated          []*ProcessRunRecord
	executions       []*LogicExecution
	checkpoints      int
	checkpointCalls  int
	failCheckpointAt int
	heartbeats       int
	onHeartbeat      func()
	listFilters      []wftypes.ProcessRunFilter
	updateCalls      int
	failUpdateAt     int
	onCheckpoint     func()
}

func newProcessRepoFake() *processRepoFake {
	return &processRepoFake{runs: map[string]*ProcessRunRecord{}}
}

// cloneRun copies a run the way the database does: every JSON column goes
// through an encode/decode round trip, so a stored run shares no memory with
// the record the service keeps working on and reads back in JSON shapes.
func cloneRun(r *ProcessRunRecord) *ProcessRunRecord {
	cp := *r
	cp.Input = jsonRoundTrip(r.Input)
	cp.Output = jsonRoundTrip(r.Output)
	cp.Trace = jsonRoundTrip(r.Trace)
	cp.NodeOutputs = jsonRoundTrip(r.NodeOutputs)
	if cp.NodeOutputs == nil {
		cp.NodeOutputs = map[string]map[string]any{}
	}
	cp.Checkpoint = jsonRoundTrip(r.Checkpoint)
	return &cp
}

func jsonRoundTrip[T any](v T) T {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

func (f *processRepoFake) ListDecisionTables(context.Context, string) ([]decisiontable.DecisionTable, error) {
	return nil, nil
}

func (f *processRepoFake) GetDecisionTable(context.Context, string) (*decisiontable.DecisionTable, error) {
	return nil, errors.New("not found")
}

func (f *processRepoFake) GetDecisionTableJDM(context.Context, string) ([]byte, error) {
	return nil, errors.New("not found")
}

func (f *processRepoFake) CreateLogicExecution(_ context.Context, ex *LogicExecution) error {
	f.executions = append(f.executions, ex)
	return nil
}

func (f *processRepoFake) ListLogicExecutions(context.Context, string, int) ([]LogicExecution, error) {
	return nil, nil
}

func (f *processRepoFake) ListRecordDecisions(context.Context, string, string, int) ([]LogicExecution, error) {
	return nil, nil
}

func (f *processRepoFake) GetLogicExecution(context.Context, string) (*LogicExecution, error) {
	return nil, errors.New("not found")
}

func (f *processRepoFake) CreateLogicProcessRun(_ context.Context, run *ProcessRunRecord) error {
	cp := cloneRun(run)
	f.runs[run.ID] = cp
	f.created = append(f.created, cloneRun(run))
	return nil
}

func (f *processRepoFake) GetLogicProcessRun(_ context.Context, id string) (*ProcessRunRecord, error) {
	if run, ok := f.runs[id]; ok {
		return cloneRun(run), nil
	}
	return nil, errProcessRunNotFound
}

func (f *processRepoFake) GetLogicProcessRunForUpdate(ctx context.Context, id string) (*ProcessRunRecord, error) {
	return f.GetLogicProcessRun(ctx, id)
}

func (f *processRepoFake) FindLogicProcessRunByIdempotency(_ context.Context, logicKey, idempotencyKey string) (*ProcessRunRecord, error) {
	if f.findErr != nil {
		return nil, f.findErr
	}
	for _, run := range f.runs {
		if run.LogicKey == logicKey && run.IdempotencyKey == idempotencyKey {
			return cloneRun(run), nil
		}
	}
	return nil, errProcessRunNotFound
}

func (f *processRepoFake) UpdateLogicProcessRun(_ context.Context, run *ProcessRunRecord) error {
	f.updateCalls++
	if f.updateCalls == f.failUpdateAt {
		return errors.New("process run update failed")
	}
	cp := cloneRun(run)
	f.runs[run.ID] = cp
	f.updated = append(f.updated, cp)
	return nil
}

func (f *processRepoFake) UpdateClaimedLogicProcessRun(_ context.Context, run *ProcessRunRecord, expected time.Time) (bool, error) {
	f.updateCalls++
	if f.updateCalls == f.failUpdateAt {
		return false, errors.New("process run update failed")
	}
	cur, ok := f.runs[run.ID]
	if !ok || cur.Status != logicProcessStatusRunning || !cur.UpdatedAt.Equal(expected) {
		return false, nil
	}
	cp := cloneRun(run)
	f.runs[run.ID] = cp
	f.updated = append(f.updated, cp)
	return true, nil
}

func (f *processRepoFake) HeartbeatLogicProcessRun(_ context.Context, id string, expected, next time.Time) (bool, error) {
	cur, ok := f.runs[id]
	if !ok || cur.Status != logicProcessStatusRunning || !cur.UpdatedAt.Equal(expected) {
		return false, nil
	}
	cur.UpdatedAt = next
	f.heartbeats++
	if f.onHeartbeat != nil {
		f.onHeartbeat()
	}
	return true, nil
}

func (f *processRepoFake) CheckpointLogicProcessRun(_ context.Context, run *ProcessRunRecord, expected time.Time, _ wftypes.ProcessRunStep) (bool, error) {
	f.checkpointCalls++
	if f.checkpointCalls == f.failCheckpointAt {
		return false, errors.New("process run checkpoint failed")
	}
	cur, ok := f.runs[run.ID]
	if !ok || cur.Status != logicProcessStatusRunning || !cur.UpdatedAt.Equal(expected) {
		return false, nil
	}
	cp := cloneRun(run)
	cp.Status = cur.Status
	f.runs[run.ID] = cp
	f.checkpoints++
	if f.onCheckpoint != nil {
		f.onCheckpoint()
	}
	return true, nil
}

// ListLogicProcessRuns mirrors the store's query: newest first by
// (created_at, id), optionally after a position, bounded by the limit.
func (f *processRepoFake) ListLogicProcessRuns(_ context.Context, filter wftypes.ProcessRunFilter) ([]ProcessRunRecord, error) {
	f.listFilters = append(f.listFilters, filter)
	var out []ProcessRunRecord
	for _, run := range f.runs {
		if filter.LogicKey != "" && run.LogicKey != filter.LogicKey {
			continue
		}
		if filter.Status != "" && run.Status != filter.Status {
			continue
		}
		if b := filter.Before; b != nil && !listedAfter(run, *b) {
			continue
		}
		out = append(out, *cloneRun(run))
	}
	sort.Slice(out, func(i, j int) bool {
		return listedAfter(&out[j], wftypes.ProcessRunPosition{CreatedAt: out[i].CreatedAt, ID: out[i].ID})
	})
	if len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, nil
}

// listedAfter reports whether run comes after pos in the newest-first order.
func listedAfter(run *ProcessRunRecord, pos wftypes.ProcessRunPosition) bool {
	if !run.CreatedAt.Equal(pos.CreatedAt) {
		return run.CreatedAt.Before(pos.CreatedAt)
	}
	return run.ID < pos.ID
}

// unpublishedRevisions is a revision store in which no rule has a published
// company revision.
type unpublishedRevisions struct{ RevisionStore }

func (unpublishedRevisions) PublishedRef(context.Context, string, string) (coderevision.PublishedRef, bool, error) {
	return coderevision.PublishedRef{}, false, nil
}

// passthroughTx stands in for the database transaction: the fake repository
// has no locks, so fn simply runs with the caller's context.
func passthroughTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func processService(repo Repository, graph wftypes.WorkflowGraph, graphOK bool) *Service {
	return NewService(repo, Hooks{
		WithTx: passthroughTx,
		CatalogEntryByKey: func(key string) *CatalogEntry {
			if key == "proc" {
				return &CatalogEntry{Kind: "process"}
			}
			return nil
		},
		ErrNotFound: func() error { return errProcessRunNotFound },
		ValidateLogicInput: func(string, map[string]any) error {
			return nil
		},
		ValidateLogicOutput: func(string, map[string]any) error {
			return nil
		},
		// The rule has no company revision: production runs the inherited
		// template graph, when there is one.
		Revisions: unpublishedRevisions{},
		InheritedBundle: func(context.Context, string) (*workflowbundle.Bundle, error) {
			if !graphOK {
				return nil, errProcessRunNotFound
			}
			return &workflowbundle.Bundle{Graph: graph}, nil
		},
		PrepareLogicGraphExecution: bindStandInInputs,
		EnvForContext: func(context.Context) nodes.Env {
			return nodes.Env{}
		},
		EnqueueAsyncProcessRun: func(context.Context, string) {},
	})
}

// bindStandInInputs stands in for the preparation of a logic graph, which
// binds the rule's input to its entry node: a logic-output or wait step that
// has no input configured and no edge to read one from gets a fixed value, so
// a test graph of one or two steps can run without spelling out its wiring.
func bindStandInInputs(wf *wftypes.Workflow, _ string, _ map[string]any) {
	wired := map[string]bool{}
	for _, e := range wf.Edges {
		if e.TargetInput != "" {
			wired[e.Target] = true
		}
	}
	for i := range wf.Nodes {
		node := &wf.Nodes[i]
		if len(node.Inputs) > 0 || wired[node.ID] {
			continue
		}
		switch node.Type {
		case "logic-output":
			node.Inputs = []wftypes.Parameter{{Name: "result", Value: map[string]any{"approved": true}}}
		case waitSignalNodeType:
			node.Inputs = []wftypes.Parameter{{Name: "context", Value: map[string]any{"require_recount": true}}}
		}
	}
}

// seedProcessRun stores a run that was started on graph. A run seeded without
// a graph models a start for which nothing was published.
func seedProcessRun(repo *processRepoFake, status string, graph wftypes.WorkflowGraph) *ProcessRunRecord {
	now := time.Now().UTC()
	run := &ProcessRunRecord{
		ID:          "run-1",
		LogicKey:    "proc",
		Status:      status,
		Input:       map[string]any{"amount": 10},
		NodeOutputs: map[string]map[string]any{},
		Trace:       map[string]any{"mode": "process"},
		Checkpoint:  wftypes.ProcessRunCheckpoint{Nodes: graph.Nodes, Edges: graph.Edges, WorkflowID: "wf-proc"},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	repo.runs[run.ID] = cloneRun(run)
	return run
}

func TestStartLogicProcessLookupFailureDoesNotCreateRun(t *testing.T) {
	repo := newProcessRepoFake()
	repo.findErr = errors.New("idempotency lookup unavailable")
	svc := processService(repo, wftypes.WorkflowGraph{}, false)
	_, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{
		IdempotencyKey: "idem-lookup-failure", Async: true,
	})
	if !errors.Is(err, repo.findErr) || len(repo.created) != 0 {
		t.Fatalf("lookup failure err=%v created=%d", err, len(repo.created))
	}
}

func TestStartLogicProcessAsyncAndIdempotent(t *testing.T) {
	repo := newProcessRepoFake()
	svc := processService(repo, wftypes.WorkflowGraph{}, false)

	run, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{
		Input:          map[string]any{"amount": 10},
		IdempotencyKey: "idem-1",
		Async:          true,
	})
	if err != nil {
		t.Fatalf("StartLogicProcess: %v", err)
	}
	if run.Status != logicProcessStatusPending || len(repo.created) != 1 {
		t.Fatalf("unexpected async run: %+v created=%d", run, len(repo.created))
	}

	again, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{IdempotencyKey: "idem-1", Async: true})
	if err != nil {
		t.Fatalf("StartLogicProcess idempotent: %v", err)
	}
	if again.ID != run.ID || len(repo.created) != 1 {
		t.Fatalf("idempotency miss: first=%s again=%s created=%d", run.ID, again.ID, len(repo.created))
	}
	if _, err := svc.StartLogicProcess(context.Background(), "table-only", StartLogicProcessRequest{}); err == nil {
		t.Fatal("expected non-process logic key to fail")
	} else {
		var appErr *apperr.AppError
		if !errors.As(err, &appErr) || appErr.Code != apperr.CodeBadRequest {
			t.Fatalf("expected bad request, got %T %v", err, err)
		}
	}
}

func TestStartLogicProcessRejectsChangedIdempotentInput(t *testing.T) {
	repo := newProcessRepoFake()
	svc := processService(repo, wftypes.WorkflowGraph{}, false)
	first, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{
		Input: map[string]any{"amount": 10}, IdempotencyKey: "idem-payload", Async: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{
		Input: map[string]any{"amount": 11}, IdempotencyKey: "idem-payload", Async: true,
	}); !apperr.IsConflict(err) {
		t.Fatalf("changed input replay must conflict, got %v", err)
	}
	replayed, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{
		Input: map[string]any{"amount": float64(10)}, IdempotencyKey: "idem-payload", Async: true,
	})
	if err != nil || replayed.ID != first.ID || len(repo.created) != 1 {
		t.Fatalf("equivalent input replay = %+v, err=%v, created=%d", replayed, err, len(repo.created))
	}
}

type createCollisionProcessRepo struct {
	*processRepoFake
	winnerInput map[string]any
}

func (r *createCollisionProcessRepo) CreateLogicProcessRun(_ context.Context, run *ProcessRunRecord) error {
	winner := cloneRun(run)
	winner.ID = "winner-run"
	winner.Input = r.winnerInput
	r.runs[winner.ID] = winner
	return errors.New("duplicate idempotency key")
}

func TestStartLogicProcessCreateCollisionChecksInput(t *testing.T) {
	for _, tc := range []struct {
		name        string
		winnerInput map[string]any
		conflict    bool
	}{
		{"matching", map[string]any{"amount": float64(10)}, false},
		{"different", map[string]any{"amount": float64(11)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &createCollisionProcessRepo{processRepoFake: newProcessRepoFake(), winnerInput: tc.winnerInput}
			svc := processService(repo, wftypes.WorkflowGraph{}, false)
			got, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{
				Input: map[string]any{"amount": 10}, IdempotencyKey: "idem-race", Async: true,
			})
			if tc.conflict {
				if !apperr.IsConflict(err) {
					t.Fatalf("changed input after collision must conflict, got %v", err)
				}
			} else if err != nil || got.ID != "winner-run" {
				t.Fatalf("matching collision replay = %+v, err=%v", got, err)
			}
		})
	}
}

func TestStartLogicProcessRecordsTheStartingUser(t *testing.T) {
	repo := newProcessRepoFake()
	svc := processService(repo, wftypes.WorkflowGraph{}, false)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "user-7"})

	run, err := svc.StartLogicProcess(ctx, "proc", StartLogicProcessRequest{Async: true})
	if err != nil {
		t.Fatalf("StartLogicProcess: %v", err)
	}
	if run.StartedBy != "user-7" || repo.created[0].StartedBy != "user-7" {
		t.Fatalf("startedBy: response=%q stored=%q, want user-7", run.StartedBy, repo.created[0].StartedBy)
	}
}

func TestAdvanceLogicProcessRun_WithTxAcquiredExecutes(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "out", Type: "logic-output"}}}
	seedProcessRun(repo, logicProcessStatusPending, graph)
	svc := processService(repo, graph, true)

	run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if run.Status != logicProcessStatusCompleted {
		t.Fatalf("expected completed after WithTx claim, got %+v", run)
	}
}

func TestAdvanceLogicProcessRun_StaleRunningReclaimed(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "out", Type: "logic-output"}}}
	run := seedProcessRun(repo, logicProcessStatusRunning, graph)
	run.UpdatedAt = time.Now().UTC().Add(-10 * time.Minute)
	repo.runs[run.ID] = cloneRun(run)
	svc := processService(repo, graph, true)

	out, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if out.Status != logicProcessStatusCompleted {
		t.Fatalf("expected stale running reclaim to complete, got %+v", out)
	}
}

func TestAdvanceLogicProcessRun_FreshRunningSkipped(t *testing.T) {
	repo := newProcessRepoFake()
	graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "out", Type: "logic-output"}}}
	seedProcessRun(repo, logicProcessStatusRunning, graph)
	svc := processService(repo, graph, true)

	out, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("AdvanceLogicProcessRun: %v", err)
	}
	if out.Status != logicProcessStatusRunning {
		t.Fatalf("expected fresh running to skip, got %+v", out)
	}
	if len(repo.executions) != 0 {
		t.Fatalf("expected no execution when skipping fresh running, got %d", len(repo.executions))
	}
}

func TestAdvanceLogicProcessRunTerminalPaths(t *testing.T) {
	outputGraph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "out", Type: "logic-output"}}}

	// A run executes the graph it was started on, so the graph is looked up
	// once, at the start: a failed lookup fails the start with its cause
	// instead of leaving a run that reports "no published process graph".
	t.Run("graph lookup error reports cause", func(t *testing.T) {
		repo := newProcessRepoFake()
		svc := processService(repo, wftypes.WorkflowGraph{}, false)
		svc.hooks.InheritedBundle = func(context.Context, string) (*workflowbundle.Bundle, error) {
			return nil, errors.New("template lookup failed")
		}
		run, err := svc.StartLogicProcess(context.Background(), "proc", StartLogicProcessRequest{})
		if run != nil || err == nil || !strings.Contains(err.Error(), "template lookup failed") || len(repo.created) != 0 {
			t.Fatalf("expected the lookup failure to fail the start, got run=%+v err=%v created=%d", run, err, len(repo.created))
		}
	})

	t.Run("no graph marks failed", func(t *testing.T) {
		repo := newProcessRepoFake()
		seedProcessRun(repo, logicProcessStatusPending, wftypes.WorkflowGraph{})
		svc := processService(repo, wftypes.WorkflowGraph{}, false)
		run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
		if err != nil {
			t.Fatalf("AdvanceLogicProcessRun: %v", err)
		}
		if run.Status != logicProcessStatusFailed || run.Error == "" || run.CompletedAt == nil {
			t.Fatalf("expected failed no-graph run, got %+v", run)
		}
	})

	t.Run("unknown node marks failed", func(t *testing.T) {
		repo := newProcessRepoFake()
		graph := wftypes.WorkflowGraph{Nodes: []wftypes.Node{{ID: "n1", Type: "missing-node"}}}
		seedProcessRun(repo, logicProcessStatusPending, graph)
		svc := processService(repo, graph, true)
		run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
		if err != nil {
			t.Fatalf("AdvanceLogicProcessRun: %v", err)
		}
		if run.Status != logicProcessStatusFailed || !strings.Contains(run.Error, "unknown node type") || run.CompletedAt == nil {
			t.Fatalf("expected unknown node failure, got %+v", run)
		}
	})

	t.Run("input conflict marks failed", func(t *testing.T) {
		repo := newProcessRepoFake()
		// Two steps deliver a value to the same input of the output step.
		graph := wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				testNode("a", testEmitNode, map[string]any{"emit": map[string]any{"verdict": map[string]any{"approved": true}}}),
				testNode("b", testEmitNode, map[string]any{"emit": map[string]any{"verdict": map[string]any{"approved": false}}}),
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{edge("a", "verdict", "out", "result"), edge("b", "verdict", "out", "result")},
		}
		seedProcessRun(repo, logicProcessStatusPending, graph)
		svc := processService(repo, graph, true)
		run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
		if err != nil {
			t.Fatalf("AdvanceLogicProcessRun: %v", err)
		}
		steps := traceSteps(t, run)
		last := steps[len(steps)-1]
		if run.Status != logicProcessStatusFailed || !strings.Contains(run.Error, `"result"`) || last["node_id"] != "out" || last["status"] != processStepError {
			t.Fatalf("expected recorded input conflict, got run=%+v steps=%+v", run, steps)
		}
	})

	t.Run("logic output completes", func(t *testing.T) {
		repo := newProcessRepoFake()
		seedProcessRun(repo, logicProcessStatusPending, outputGraph)
		svc := processService(repo, outputGraph, true)
		run, err := svc.AdvanceLogicProcessRun(context.Background(), "run-1")
		if err != nil {
			t.Fatalf("AdvanceLogicProcessRun: %v", err)
		}
		if run.Status != logicProcessStatusCompleted || run.Output == nil || len(repo.executions) != 1 {
			t.Fatalf("expected completed run and audit execution, got run=%+v executions=%d", run, len(repo.executions))
		}
	})

	// Two steps emit the same field. The step behind them reads it by its bare
	// key and gets the value of the one that ran last, whichever id sorts
	// first and wherever the canvas saved the nodes.
	t.Run("input resolution follows prior graph order", func(t *testing.T) {
		repo := newProcessRepoFake()
		graph := wftypes.WorkflowGraph{
			Nodes: []wftypes.Node{
				testNode("z", testEmitNode, map[string]any{"emit": map[string]any{"status": "second"}}),
				testNode("reader", testRecordNode, map[string]any{"context": "{{ json.status }}"}),
				testNode("a", testEmitNode, map[string]any{"emit": map[string]any{"status": "first"}}),
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{edge("a", "", "z", ""), edge("z", "", "reader", ""), edge("reader", "", "out", "")},
		}
		seedProcessRun(repo, logicProcessStatusPending, graph)
		svc := processService(repo, graph, true)
		ctx, log := withNodeRunLog(context.Background())
		run, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
		if err != nil || run.Status != logicProcessStatusCompleted {
			t.Fatalf("process failed: run=%+v err=%v", run, err)
		}
		if ran := log.executed(); len(ran) != 3 || ran[0] != "a" || ran[1] != "z" || ran[2] != "reader" {
			t.Fatalf("the steps ran as %v, want a, z, reader", ran)
		}
		if got := log.inputsOf("reader")["context"]; got != "second" {
			t.Fatalf("resolved inputs without prior graph order: json.status = %v, want the value of the step that ran last", got)
		}
	})
}

func traceSteps(t *testing.T, run *LogicProcessRun) []map[string]any {
	t.Helper()
	var trace map[string]any
	if err := json.Unmarshal(run.Trace, &trace); err != nil {
		t.Fatalf("decode trace %s: %v", run.Trace, err)
	}
	return restoreTraceSteps(trace)
}

func TestCancelLogicProcess(t *testing.T) {
	t.Run("cancels an active run and stays cancelled", func(t *testing.T) {
		repo := newProcessRepoFake()
		active := seedProcessRun(repo, logicProcessStatusRunning, wftypes.WorkflowGraph{})
		svc := processService(repo, wftypes.WorkflowGraph{}, false)

		cancelled, err := svc.CancelLogicProcess(context.Background(), active.ID)
		if err != nil {
			t.Fatalf("CancelLogicProcess: %v", err)
		}
		if cancelled.Status != logicProcessStatusCancelled || cancelled.CompletedAt == nil {
			t.Fatalf("expected cancelled run, got %+v", cancelled)
		}
		again, err := svc.CancelLogicProcess(context.Background(), active.ID)
		if err != nil || again.Status != logicProcessStatusCancelled {
			t.Fatalf("cancelling twice must be a no-op: run=%+v err=%v", again, err)
		}
	})

	// A run that finished on its own cannot be cancelled: answering "ok" would
	// tell the caller it stopped something that had already run to its end.
	for _, finished := range []string{logicProcessStatusCompleted, logicProcessStatusFailed} {
		t.Run("rejects a run that finished with "+finished, func(t *testing.T) {
			repo := newProcessRepoFake()
			done := seedProcessRun(repo, finished, wftypes.WorkflowGraph{})
			svc := processService(repo, wftypes.WorkflowGraph{}, false)

			_, err := svc.CancelLogicProcess(context.Background(), done.ID)
			if !apperr.IsConflict(err) {
				t.Fatalf("cancel of a %s run: err=%v, want a conflict", finished, err)
			}
			if got := repo.runs[done.ID].Status; got != finished {
				t.Fatalf("cancel overwrote the finished run: status=%s", got)
			}
		})
	}

	t.Run("unknown run is not found", func(t *testing.T) {
		svc := processService(newProcessRepoFake(), wftypes.WorkflowGraph{}, false)
		if _, err := svc.CancelLogicProcess(context.Background(), "missing"); !apperr.IsNotFound(err) {
			t.Fatalf("cancel of an unknown run: err=%v, want not found", err)
		}
	})
}

func TestGetLogicProcessRun(t *testing.T) {
	repo := newProcessRepoFake()
	seedProcessRun(repo, logicProcessStatusPending, wftypes.WorkflowGraph{})
	svc := processService(repo, wftypes.WorkflowGraph{}, false)

	got, err := svc.GetLogicProcessRun(context.Background(), "run-1")
	if err != nil || got.ID != "run-1" {
		t.Fatalf("GetLogicProcessRun got=%+v err=%v", got, err)
	}
	if _, err := svc.GetLogicProcessRun(context.Background(), "missing"); !apperr.IsNotFound(err) {
		t.Fatalf("unknown run: err=%v, want not found", err)
	}
}

func TestExecuteProcessNodeKeepsClaimAlive(t *testing.T) {
	repo := newProcessRepoFake()
	rec := &ProcessRunRecord{ID: "run-1", Status: logicProcessStatusRunning, UpdatedAt: leaseNow()}
	repo.runs[rec.ID] = cloneRun(rec)
	heartbeat := make(chan struct{}, 1)
	repo.onHeartbeat = func() {
		select {
		case heartbeat <- struct{}{}:
		default:
		}
	}
	svc := &Service{repo: repo}
	_, runErr, heartbeatErr := svc.executeProcessNodeWithHeartbeat(context.Background(), rec, time.Millisecond,
		func(ctx context.Context) (nodes.NodeResult, error) {
			select {
			case <-heartbeat:
				return nodes.NodeResult{}, nil
			case <-ctx.Done():
				return nodes.NodeResult{}, ctx.Err()
			}
		})
	if runErr != nil || heartbeatErr != nil || repo.heartbeats == 0 || !repo.runs[rec.ID].UpdatedAt.Equal(rec.UpdatedAt) {
		t.Fatalf("node heartbeat: runErr=%v heartbeatErr=%v heartbeats=%d", runErr, heartbeatErr, repo.heartbeats)
	}
}

func TestExecuteProcessNodeStopsAfterClaimLoss(t *testing.T) {
	repo := newProcessRepoFake()
	rec := &ProcessRunRecord{ID: "run-1", Status: logicProcessStatusRunning, UpdatedAt: leaseNow()}
	repo.runs[rec.ID] = &ProcessRunRecord{ID: rec.ID, Status: logicProcessStatusRunning, UpdatedAt: rec.UpdatedAt.Add(-time.Second)}
	svc := &Service{repo: repo}
	_, _, heartbeatErr := svc.executeProcessNodeWithHeartbeat(context.Background(), rec, time.Millisecond,
		func(ctx context.Context) (nodes.NodeResult, error) {
			<-ctx.Done()
			return nodes.NodeResult{}, ctx.Err()
		})
	if heartbeatErr == nil || !strings.Contains(heartbeatErr.Error(), "claim lost") {
		t.Fatalf("node continued after losing its claim: %v", heartbeatErr)
	}
}
