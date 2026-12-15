package logic

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// callerTx stands in for the transaction a business operation (submitting an
// expense, deciding an approval request) holds while it calls the runner. The
// fake repository never touches it.
type callerTx struct{ pgx.Tx }

func inCallerTransaction(ctx context.Context) context.Context {
	return db.ContextWithTx(ctx, callerTx{})
}

// errNestedTx is what the application's connection pool answers when a
// transaction is begun while the context already carries one.
var errNestedTx = errors.New("rls pool: cannot begin nested transaction without savepoints")

// callerTxProcessService is a process service whose own transactions behave
// like the application pool's: refused inside a caller's transaction, and
// counted otherwise.
func callerTxProcessService(repo *processRepoFake, graph *wftypes.WorkflowGraph) (*Service, *int) {
	svc := graphProcessService(repo, graph)
	own := 0
	svc.hooks.WithTx = func(ctx context.Context, fn func(context.Context) error) error {
		if db.TxFromContext(ctx) != nil {
			return errNestedTx
		}
		own++
		return fn(ctx)
	}
	return svc, &own
}

// A business transaction that starts a process (an expense routed for
// approval) gets the run parked on its wait step. The runner used to open a
// transaction of its own for the first advance: inside the caller's that is
// refused, so the start failed, the caller fell back to its default route and
// the run it had already inserted was never linked to anything.
func TestStartLogicProcess_InsideCallerTransactionRunsToTheWaitStep(t *testing.T) {
	repo := newProcessRepoFake()
	graph := approvalGraph()
	svc, ownTx := callerTxProcessService(repo, &graph)
	ctx, ran := withNodeRunLog(inCallerTransaction(context.Background()))

	run, err := svc.StartLogicProcess(ctx, "proc", StartLogicProcessRequest{Input: map[string]any{"amount": 900}})
	if err != nil {
		t.Fatalf("StartLogicProcess inside a transaction: %v", err)
	}
	if run.Status != logicProcessStatusWaiting || run.WaitNodeID != "wait" || run.WaitSignalName != "approval.decision" {
		t.Fatalf("run did not park on the approval step: %+v", run)
	}
	if *ownTx != 0 {
		t.Fatalf("the runner opened %d transaction(s) of its own inside the caller's", *ownTx)
	}
	if got := ran.executed(); !reflect.DeepEqual(got, []string{"gate"}) {
		t.Fatalf("executed %v, want the steps up to the wait", got)
	}
	if stored := repo.runs[run.ID]; stored.Status != logicProcessStatusWaiting {
		t.Fatalf("stored run status = %q, want waiting", stored.Status)
	}
}

// A decision recorded in a business transaction is applied to the run in that
// transaction and nothing behind the wait step executes yet: those steps would
// act on a decision that can still roll back. After the commit an ordinary
// advance carries the decision through.
func TestSignalLogicProcess_InsideCallerTransactionAppliesTheDecisionAndDefersTheRest(t *testing.T) {
	for _, decision := range []string{"approved", "rejected"} {
		t.Run(decision, func(t *testing.T) {
			repo := newProcessRepoFake()
			waitingRun(repo)
			graph := approvalGraph()
			svc, ownTx := callerTxProcessService(repo, &graph)
			txCtx, ranInTx := withNodeRunLog(inCallerTransaction(context.Background()))

			signalled, err := svc.SignalLogicProcess(txCtx, "run-1", SignalLogicProcessRequest{
				SignalName: "approval.decision", WaitNodeID: "wait",
				Payload: map[string]any{"decision": decision, "decided_by": "user-9"},
			})
			if err != nil {
				t.Fatalf("SignalLogicProcess inside a transaction: %v", err)
			}
			if signalled.Status != logicProcessStatusPending || signalled.WaitNodeID != "" {
				t.Fatalf("signalled run = %+v, want pending and no longer waiting", signalled)
			}
			if *ownTx != 0 || repo.updateCalls != 1 {
				t.Fatalf("own transactions=%d writes=%d, want the one signal write in the caller's transaction", *ownTx, repo.updateCalls)
			}
			if got := ranInTx.executed(); len(got) != 0 {
				t.Fatalf("steps behind the wait ran before the caller committed: %v", got)
			}
			stored := repo.runs["run-1"]
			answer, _ := stored.NodeOutputs["wait"]["context"].(map[string]any)
			if stored.Status != logicProcessStatusPending || answer["decision"] != decision || answer["signal_received"] != true {
				t.Fatalf("stored run status=%q wait output=%v", stored.Status, stored.NodeOutputs["wait"])
			}

			// The decision cannot be delivered twice, even before the run resumes.
			_, err = svc.SignalLogicProcess(txCtx, "run-1", SignalLogicProcessRequest{
				SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
			})
			if !apperr.IsConflict(err) {
				t.Fatalf("second delivery of the decision: err=%v, want a conflict", err)
			}

			ctx, ran := withNodeRunLog(context.Background())
			done, err := svc.AdvanceLogicProcessRun(ctx, "run-1")
			if err != nil {
				t.Fatalf("advance after the commit: %v", err)
			}
			if done.Status != logicProcessStatusCompleted {
				t.Fatalf("resumed run: status=%q error=%q", done.Status, done.Error)
			}
			notified, _ := ran.inputsOf("notify")["context"].(map[string]any)
			if notified["decision"] != decision || notified["decided_by"] != "user-9" {
				t.Fatalf("step behind the wait received %v, want the %s decision", notified, decision)
			}
			if out := decodeOutput(t, done); out["decision"] != decision || out["amount"] != float64(900) {
				t.Fatalf("output = %v, want the paused context overlaid with the decision", out)
			}
		})
	}
}

// A request withdrawn in a business transaction cancels its run there.
func TestCancelLogicProcess_InsideCallerTransaction(t *testing.T) {
	repo := newProcessRepoFake()
	waitingRun(repo)
	graph := approvalGraph()
	svc, ownTx := callerTxProcessService(repo, &graph)

	cancelled, err := svc.CancelLogicProcess(inCallerTransaction(context.Background()), "run-1")
	if err != nil {
		t.Fatalf("CancelLogicProcess inside a transaction: %v", err)
	}
	if cancelled.Status != logicProcessStatusCancelled || repo.runs["run-1"].Status != logicProcessStatusCancelled {
		t.Fatalf("cancelled run = %+v stored=%q", cancelled, repo.runs["run-1"].Status)
	}
	if *ownTx != 0 {
		t.Fatalf("the runner opened %d transaction(s) of its own inside the caller's", *ownTx)
	}
}

// Outside a caller's transaction nothing changes: the signal commits in the
// runner's own transaction and the run continues at once.
func TestSignalLogicProcess_OutsideATransactionStillResumesAtOnce(t *testing.T) {
	repo := newProcessRepoFake()
	waitingRun(repo)
	graph := approvalGraph()
	svc, ownTx := callerTxProcessService(repo, &graph)

	done, err := svc.SignalLogicProcess(context.Background(), "run-1", SignalLogicProcessRequest{
		SignalName: "approval.decision", Payload: map[string]any{"decision": "approved"},
	})
	if err != nil {
		t.Fatalf("SignalLogicProcess: %v", err)
	}
	if done.Status != logicProcessStatusCompleted || *ownTx == 0 {
		t.Fatalf("status=%q own transactions=%d, want a completed run written in the runner's own transactions", done.Status, *ownTx)
	}
}

// The lease heartbeat runs on a second goroutine through the run's store. A
// run advanced in the caller's transaction must not get one: the transaction
// belongs to the goroutine executing the node.
func TestExecuteProcessNode_InsideCallerTransactionSendsNoHeartbeat(t *testing.T) {
	repo := newProcessRepoFake()
	rec := &ProcessRunRecord{ID: "run-1", Status: logicProcessStatusRunning, UpdatedAt: leaseNow()}
	repo.runs[rec.ID] = cloneRun(rec)
	svc := &Service{repo: repo}

	res, runErr, claimErr := svc.executeProcessNodeWithHeartbeat(inCallerTransaction(context.Background()), rec, time.Millisecond,
		func(context.Context) (nodes.NodeResult, error) {
			time.Sleep(20 * time.Millisecond)
			return nodes.NodeResult{Outputs: map[string]any{"done": true}}, nil
		})
	if runErr != nil || claimErr != nil || res.Outputs["done"] != true {
		t.Fatalf("node result=%v runErr=%v claimErr=%v", res.Outputs, runErr, claimErr)
	}
	if repo.heartbeats != 0 {
		t.Fatalf("%d heartbeat(s) were sent through the caller's transaction", repo.heartbeats)
	}
}
