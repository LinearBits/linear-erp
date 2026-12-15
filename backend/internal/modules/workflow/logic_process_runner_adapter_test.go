package workflow

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// signalStoreRepo serves one waiting run and keeps the signal written to it.
type signalStoreRepo struct {
	logicsvc.Repository
	run    logicsvc.ProcessRunRecord
	stored *logicsvc.ProcessRunRecord
}

func (r *signalStoreRepo) GetLogicProcessRunForUpdate(context.Context, string) (*logicsvc.ProcessRunRecord, error) {
	run := r.run
	run.NodeOutputs = map[string]map[string]any{}
	return &run, nil
}

func (r *signalStoreRepo) UpdateLogicProcessRun(_ context.Context, run *logicsvc.ProcessRunRecord) error {
	r.stored = run
	return nil
}

// resumeHost records the runs the process worker is asked to advance.
type resumeHost struct{ advanced chan advancedRun }

type advancedRun struct {
	runID string
	scope tenant.Scope
	inTx  bool
}

func (h resumeHost) AdvanceLogicProcessRun(ctx context.Context, runID string) error {
	h.advanced <- advancedRun{runID: runID, scope: tenant.FromContext(ctx), inTx: db.TxFromContext(ctx) != nil}
	return nil
}

func (resumeHost) ListActiveProcessRuns(context.Context, int, string) ([]orchestration.PendingProcessRun, error) {
	return nil, nil
}

type callerHeldTx struct{ pgx.Tx }

// A decision recorded by another module arrives through the neutral process
// runner inside that module's transaction. The adapter must hand the wait step
// to the logic service (or a repeated decision answers the run's next step),
// must not open a transaction of its own, and must queue the resume: the logic
// service leaves a run signalled in a caller's transaction pending.
func TestProcessRunnerAdapter_SignalInsideCallerTransactionQueuesTheResume(t *testing.T) {
	repo := &signalStoreRepo{run: logicsvc.ProcessRunRecord{
		ID: "run-1", LogicKey: "approval.route", Status: "waiting",
		WaitNodeID: "wait", WaitSignalName: "approval.decision",
	}}
	host := resumeHost{advanced: make(chan advancedRun, 1)}
	worker := orchestration.NewProcessRunWorker(host, 1, 4)
	worker.Start(context.Background())
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = worker.Shutdown(ctx)
	})
	svc := &Service{
		processWorker: worker,
		logic: logicsvc.NewService(repo, logicsvc.Hooks{
			WithTx: func(context.Context, func(context.Context) error) error {
				return errors.New("the runner opened a transaction of its own inside the caller's")
			},
		}),
	}
	adapter := &logicProcessRunnerAdapter{svc: svc}
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"}
	txCtx := db.ContextWithTx(tenant.WithScope(context.Background(), scope), callerHeldTx{})

	_, err := adapter.Signal(txCtx, "run-1", process.Answer{SignalName: "approval.decision", WaitNodeID: "level-2"})
	if !apperr.IsConflict(err) || repo.stored != nil {
		t.Fatalf("answer for another wait step: err=%v stored=%+v, want a conflict and no write", err, repo.stored)
	}

	run, err := adapter.Signal(txCtx, "run-1", process.Answer{
		SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
	})
	if err != nil {
		t.Fatalf("Signal: %v", err)
	}
	if run.Status != "pending" || repo.stored == nil || repo.stored.Status != "pending" {
		t.Fatalf("signalled run = %+v stored=%+v, want pending", run, repo.stored)
	}
	answered, _ := repo.stored.NodeOutputs["wait"]["context"].(map[string]any)
	if answered["decision"] != "approved" {
		t.Fatalf("wait step output = %v, want the decision", repo.stored.NodeOutputs["wait"])
	}

	select {
	case got := <-host.advanced:
		want := advancedRun{runID: "run-1", scope: scope}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("queued resume = %+v, want %+v outside the caller's transaction", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the signalled run was not queued for the process worker")
	}
}

func TestToProcessRun_CarriesTheWaitStep(t *testing.T) {
	run, err := toProcessRun(&LogicProcessRun{ID: "run-1", Status: "waiting", WaitNodeID: "wait", WaitSignalName: "approval.decision"})
	if err != nil {
		t.Fatal(err)
	}
	if run.WaitNodeID != "wait" || run.WaitSignalName != "approval.decision" {
		t.Fatalf("run = %+v, want the wait step it is paused at", run)
	}
}

// approvalRunRepo serves at most one run and keeps what is written to it.
type approvalRunRepo struct {
	logicsvc.Repository
	run    *logicsvc.ProcessRunRecord
	stored *logicsvc.ProcessRunRecord
}

var errApprovalRunMissing = errors.New("process run not found")

func (r *approvalRunRepo) GetLogicProcessRunForUpdate(context.Context, string) (*logicsvc.ProcessRunRecord, error) {
	if r.run == nil {
		return nil, errApprovalRunMissing
	}
	run := *r.run
	run.NodeOutputs = map[string]map[string]any{}
	return &run, nil
}

func (r *approvalRunRepo) UpdateLogicProcessRun(_ context.Context, run *logicsvc.ProcessRunRecord) error {
	r.stored = run
	return nil
}

// An approval decision recorded by another module travels through
// route.DeliverApprovalDecision and the process registry to this module's
// runner. The outcome it reports depends on the error kinds the logic service
// answers with (conflict for a run that is not at that wait step, not found
// for a run outside the caller's scope), so the chain is pinned end to end.
func TestApprovalDecision_ThroughTheRegisteredRunner(t *testing.T) {
	waiting := func(status string) *logicsvc.ProcessRunRecord {
		run := &logicsvc.ProcessRunRecord{ID: "run-1", LogicKey: route.ApprovalRouteLogicKey, Status: status}
		if status == "waiting" {
			run.WaitNodeID, run.WaitSignalName = "wait", "approval.decision"
		}
		return run
	}
	for _, tc := range []struct {
		name       string
		run        *logicsvc.ProcessRunRecord
		decision   route.ApprovalDecision
		outcome    string
		wantStatus string
		wantAnswer map[string]any
	}{
		{
			name: "approved", run: waiting("waiting"),
			decision: route.ApprovalDecision{Status: route.ApprovalApproved, DecidedBy: "approver-1"},
			outcome:  route.DeliveryResumed, wantStatus: "pending",
			wantAnswer: map[string]any{
				"decision": "approved", "decided_by": "approver-1", "signal_received": true,
				"approval_id": "apr-1", "entity_type": "expense", "entity_id": "exp-1",
			},
		},
		{
			name: "rejected", run: waiting("waiting"),
			decision: route.ApprovalDecision{Status: route.ApprovalRejected, Reason: "over budget", DecidedBy: "approver-1"},
			outcome:  route.DeliveryResumed, wantStatus: "pending",
			wantAnswer: map[string]any{
				"decision": "rejected", "reason": "over budget", "decided_by": "approver-1", "signal_received": true,
				"approval_id": "apr-1", "entity_type": "expense", "entity_id": "exp-1",
			},
		},
		{
			name: "request cancelled", run: waiting("waiting"),
			decision: route.ApprovalDecision{Status: route.ApprovalCancelled},
			outcome:  route.DeliveryCancelled, wantStatus: "cancelled",
		},
		{
			name: "run already finished", run: waiting("success"),
			decision: route.ApprovalDecision{Status: route.ApprovalApproved},
			outcome:  route.DeliveryNotWaiting,
		},
		{
			name: "finished run is not cancelled", run: waiting("error"),
			decision: route.ApprovalDecision{Status: route.ApprovalCancelled},
			outcome:  route.DeliveryNotWaiting,
		},
		{
			name:     "run outside the caller's tenant and company",
			decision: route.ApprovalDecision{Status: route.ApprovalApproved},
			outcome:  route.DeliveryNotFound,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &approvalRunRepo{run: tc.run}
			svc := &Service{logic: logicsvc.NewService(repo, logicsvc.Hooks{
				ErrNotFound: func() error { return errApprovalRunMissing },
			})}
			process.Register(&logicProcessRunnerAdapter{svc: svc})
			t.Cleanup(func() { process.Register(nil) })
			txCtx := db.ContextWithTx(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), callerHeldTx{})
			request := map[string]any{
				"id": "apr-1", "entity_type": "expense", "entity_id": "exp-1",
				"raw_payload": map[string]any{
					"process_run_id": "run-1", "process_wait_node_id": "wait", "process_wait_signal": "approval.decision",
				},
			}

			delivery, err := route.DeliverApprovalDecision(txCtx, request, tc.decision)
			if err != nil {
				t.Fatalf("DeliverApprovalDecision: %v", err)
			}
			if delivery.Outcome != tc.outcome {
				t.Fatalf("outcome = %q, want %q", delivery.Outcome, tc.outcome)
			}
			if tc.wantStatus == "" {
				if repo.stored != nil {
					t.Fatalf("the run was written although the decision could not reach it: %+v", repo.stored)
				}
				return
			}
			if repo.stored == nil || repo.stored.Status != tc.wantStatus {
				t.Fatalf("stored run = %+v, want status %s", repo.stored, tc.wantStatus)
			}
			if tc.wantAnswer != nil {
				if got := repo.stored.NodeOutputs["wait"]["context"]; !reflect.DeepEqual(got, tc.wantAnswer) {
					t.Fatalf("wait step was answered with %v, want %v", got, tc.wantAnswer)
				}
			}
		})
	}
}

// storedRunTx is the caller's transaction over a database that holds one
// waiting run: it serves the run's row to the lock and records the writes.
type storedRunTx struct {
	pgx.Tx
	queries []string
	writes  []string
	args    [][]any
}

func (tx *storedRunTx) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	tx.queries = append(tx.queries, sql)
	tx.args = append(tx.args, args)
	now := time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC)
	var completedAt *time.Time
	row := []any{
		"run-1", route.ApprovalRouteLogicKey, "waiting", "", []byte(`{"entity_id":"exp-1"}`), []byte(nil), "",
		[]byte(`{"mode":"process"}`), []byte(nil), "wait", "approval.decision", 2, []byte(`{}`),
		now, now, completedAt, "requester-1",
	}
	return mockRow{scanFunc: func(dest ...any) error {
		if len(dest) != len(row) {
			return errors.New("column count does not match the scan destinations")
		}
		for i, value := range row {
			reflect.ValueOf(dest[i]).Elem().Set(reflect.ValueOf(value))
		}
		return nil
	}}
}

func (tx *storedRunTx) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx.writes = append(tx.writes, sql)
	tx.args = append(tx.args, args)
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

// The application's pool refuses to begin a transaction while the context
// carries one. With the production wiring (the module's own hooks, its store
// and the row-security pool) a signal or a cancellation inside another
// module's transaction must therefore go through that transaction alone. It
// used to ask the pool for a transaction of its own and fail, which is why no
// module could start, signal or cancel a run as part of its own change.
func TestProcessRunner_WorksInsideACallersTransactionOnTheApplicationPool(t *testing.T) {
	newService := func() *Service {
		svc := &Service{repo: NewRepository(db.NewRLSPool(emptyPool{}))}
		svc.logic = logicsvc.NewService(logicRepoAdapter{repo: svc.repo}, newLogicHooks(svc))
		return svc
	}
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "approver-1"}

	t.Run("signal", func(t *testing.T) {
		tx := &storedRunTx{}
		ctx := db.ContextWithTx(tenant.WithScope(context.Background(), scope), tx)
		run, err := (&logicProcessRunnerAdapter{svc: newService()}).Signal(ctx, "run-1", process.Answer{
			SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
		})
		if err != nil {
			t.Fatalf("Signal inside a transaction: %v", err)
		}
		if run.Status != "pending" || len(tx.writes) != 1 || !strings.Contains(tx.writes[0], "UPDATE logic_process_runs") {
			t.Fatalf("run=%+v writes=%v, want the signal written once through the caller's transaction", run, tx.writes)
		}
		if lock := tx.args[0]; !reflect.DeepEqual(lock, []any{"run-1", "t1", "c1"}) {
			t.Fatalf("lock args = %v, want the run in the caller's tenant and company", lock)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		tx := &storedRunTx{}
		ctx := db.ContextWithTx(tenant.WithScope(context.Background(), scope), tx)
		run, err := (&logicProcessRunnerAdapter{svc: newService()}).Cancel(ctx, "run-1")
		if err != nil {
			t.Fatalf("Cancel inside a transaction: %v", err)
		}
		if run.Status != "cancelled" || len(tx.writes) != 1 {
			t.Fatalf("run=%+v writes=%v, want the cancellation written once through the caller's transaction", run, tx.writes)
		}
	})
}
