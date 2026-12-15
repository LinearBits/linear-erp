//go:build integration

package workflow

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/process"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// callerTxHarness is the module as the server wires it (row-security pool,
// registered process runner, running process worker) over the integration
// database, in the scope of one of its companies.
type callerTxHarness struct {
	t      *testing.T
	pool   *pgxpool.Pool
	rls    *db.RLSPool
	svc    *Service
	scoped context.Context
}

func newCallerTxHarness(t *testing.T) *callerTxHarness {
	t.Helper()
	base, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	bypass := tenant.BypassContext(base)
	pool := testutil.OpenIntegrationPool(t, bypass)
	var tenantID, companyID string
	if err := pool.QueryRow(bypass, `SELECT tenant_id::text, id FROM companies LIMIT 1`).Scan(&tenantID, &companyID); err != nil {
		t.Skipf("no company in integration DB: %v", err)
	}
	rls := db.NewRLSPool(pool, db.WithBypassPool(pool)) // the admin pool is a superuser
	entityRepo := repository.NewPostgresEntityRepository(pool)
	svc := NewService(ServiceDeps{
		Repo: NewRepository(rls), CRUD: crud.NewCRUDPort(entityRepo),
		Flags: features.NewService(entityRepo), TxMgr: testutil.NoOpTxManager{},
	})
	t.Cleanup(func() {
		_ = svc.StopProcessRunWorker(10 * time.Second)
		svc.StopFlagCache()
		process.Register(nil)
		runner.Register(nil)
	})
	scope := tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: uuid.NewString(), Role: "manager"}
	return &callerTxHarness{t: t, pool: pool, rls: rls, svc: svc, scoped: tenant.WithScope(base, scope)}
}

// begin opens the transaction of a business operation, the way the server's
// transaction manager does on the row-security pool, and returns the context
// that operation runs in.
func (h *callerTxHarness) begin() (pgx.Tx, context.Context) {
	h.t.Helper()
	tx, err := h.rls.BeginTx(h.scoped, pgx.TxOptions{})
	if err != nil {
		h.t.Fatalf("begin the caller's transaction: %v", err)
	}
	h.t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx, db.ContextWithTx(h.scoped, tx)
}

// seedWaitingRun commits a run parked on the approval step of a three-step
// graph (input, wait, output) and returns its id. The run is written inside
// one transaction so the worker's recovery pass never sees it half-built.
func (h *callerTxHarness) seedWaitingRun(logicKey string) string {
	h.t.Helper()
	store := logicRepoAdapter{repo: h.svc.repo}
	now := time.Now().UTC().Truncate(time.Microsecond)
	// The graph is pinned when the run is created, as StartLogicProcess does:
	// the store writes it once and never with a later update.
	run := &logicsvc.ProcessRunRecord{
		ID: uuid.NewString(), LogicKey: logicKey, Status: "pending",
		Input:       map[string]any{"amount": 900},
		NodeOutputs: map[string]map[string]any{},
		Trace:       map[string]any{"mode": "process"},
		Checkpoint: wftypes.ProcessRunCheckpoint{
			Nodes: []wftypes.Node{
				{ID: "in", Type: "logic-input"},
				{ID: "wait", Type: "logic-wait-signal", Metadata: map[string]string{"signalName": "approval.decision"}},
				{ID: "out", Type: "logic-output"},
			},
			Edges: []wftypes.Edge{
				{Source: "in", SourceOutput: "payload", Target: "wait", TargetInput: "context"},
				{Source: "wait", SourceOutput: "result", Target: "out", TargetInput: "result"},
			},
		},
		CreatedAt: now, UpdatedAt: now,
	}
	tx, txCtx := h.begin()
	if err := store.CreateLogicProcessRun(txCtx, run); err != nil {
		h.t.Fatalf("create run: %v", err)
	}
	run.Status, run.WaitNodeID, run.WaitSignalName = "waiting", "wait", "approval.decision"
	run.NodeOutputs["in"] = map[string]any{"payload": map[string]any{"amount": 900}}
	run.Checkpoint.WaitContext = map[string]any{"amount": 900}
	if err := store.UpdateLogicProcessRun(txCtx, run); err != nil {
		h.t.Fatalf("park run on its wait step: %v", err)
	}
	if err := tx.Commit(h.scoped); err != nil {
		h.t.Fatalf("commit seeded run: %v", err)
	}
	return run.ID
}

// run reads a run through a connection of its own, outside any transaction.
func (h *callerTxHarness) run(runID string) *LogicProcessRun {
	h.t.Helper()
	run, err := h.svc.GetLogicProcessRun(h.scoped, runID)
	if err != nil {
		h.t.Fatalf("read run %s: %v", runID, err)
	}
	return run
}

// blockedBy counts the sessions that wait for a lock tx holds.
func (h *callerTxHarness) blockedBy(tx pgx.Tx) int {
	h.t.Helper()
	var pid int32
	if err := tx.QueryRow(h.scoped, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		h.t.Fatalf("read the transaction's backend pid: %v", err)
	}
	var blocked int
	if err := h.pool.QueryRow(tenant.BypassContext(h.scoped),
		`SELECT count(*) FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, pid).Scan(&blocked); err != nil {
		h.t.Fatalf("read blocked sessions: %v", err)
	}
	return blocked
}

func (h *callerTxHarness) eventually(what string, ok func() bool) {
	h.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func approvalAnswer() process.Answer {
	return process.Answer{
		SignalName: "approval.decision", WaitNodeID: "wait",
		Payload: map[string]any{"decision": route.ApprovalApproved, "decided_by": "approver-it"},
	}
}

// A decision recorded in a business transaction signals its run in that
// transaction. What makes that safe is database behaviour no fake has: the
// signalled row stays locked and invisible until the transaction ends, the
// process worker's claim of the queued resume waits on that lock, and what it
// then reads is the committed state. After a commit the worker carries the
// decision through the steps behind the wait; after a rollback it finds the
// run still waiting and leaves it alone.
func TestProcessRunSignal_CommitsAndRollsBackWithTheCallersTransaction_Integration(t *testing.T) {
	h := newCallerTxHarness(t)
	logicKey := "it.approval." + uuid.NewString()
	t.Cleanup(func() {
		bypass := tenant.BypassContext(context.Background())
		_, _ = h.pool.Exec(bypass, `DELETE FROM logic_process_runs WHERE logic_key = $1`, logicKey)
		_, _ = h.pool.Exec(bypass, `DELETE FROM logic_executions WHERE logic_key = $1`, logicKey)
	})

	// signalInTx answers the run inside a caller's transaction and waits
	// until the worker's queued resume is blocked on the run's row.
	signalInTx := func(t *testing.T, runID string) pgx.Tx {
		t.Helper()
		tx, txCtx := h.begin()
		signalled, err := process.Signal(txCtx, runID, approvalAnswer())
		if err != nil {
			t.Fatalf("signal inside the caller's transaction: %v", err)
		}
		if signalled.Status != "pending" {
			t.Fatalf("signalled run status = %q, want pending until the transaction commits", signalled.Status)
		}
		h.eventually("the worker's resume waits on the run's row lock", func() bool { return h.blockedBy(tx) > 0 })
		if outside := h.run(runID); outside.Status != "waiting" || outside.WaitNodeID != "wait" {
			t.Fatalf("before the commit other sessions see status=%q wait step=%q, want the run still waiting", outside.Status, outside.WaitNodeID)
		}
		return tx
	}

	t.Run("commit", func(t *testing.T) {
		runID := h.seedWaitingRun(logicKey)
		tx := signalInTx(t, runID)

		if err := tx.Commit(h.scoped); err != nil {
			t.Fatalf("commit: %v", err)
		}

		h.eventually("the worker finishes the run", func() bool { return h.run(runID).Status == "success" })
		var output map[string]any
		if err := json.Unmarshal(h.run(runID).Output, &output); err != nil {
			t.Fatalf("decode output: %v", err)
		}
		if output["decision"] != route.ApprovalApproved || output["decided_by"] != "approver-it" ||
			output["amount"] != float64(900) || output["signal_received"] != true {
			t.Fatalf("output = %v, want the paused context overlaid with the decision", output)
		}
	})

	t.Run("rollback", func(t *testing.T) {
		runID := h.seedWaitingRun(logicKey)
		processed := h.svc.processWorker.Stats().Processed
		tx := signalInTx(t, runID)

		if err := tx.Rollback(h.scoped); err != nil {
			t.Fatalf("rollback: %v", err)
		}

		h.eventually("the worker's resume returns", func() bool { return h.svc.processWorker.Stats().Processed > processed })
		left := h.run(runID)
		if left.Status != "waiting" || left.WaitNodeID != "wait" || left.WaitSignalName != "approval.decision" {
			t.Fatalf("after the rollback the run is status=%q wait step=%q signal=%q, want it waiting as before", left.Status, left.WaitNodeID, left.WaitSignalName)
		}
		// The decision was never made: the run can still be answered.
		if _, err := h.svc.SignalLogicProcess(h.scoped, runID, SignalLogicProcessRequest{
			SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": route.ApprovalRejected},
		}); err != nil {
			t.Fatalf("answer after the rollback: %v", err)
		}
		h.eventually("the answered run finishes", func() bool { return h.run(runID).Status == "success" })
	})

	t.Run("cancel in a transaction that rolls back", func(t *testing.T) {
		runID := h.seedWaitingRun(logicKey)
		tx, txCtx := h.begin()
		cancelled, err := process.Cancel(txCtx, runID)
		if err != nil || cancelled.Status != "cancelled" {
			t.Fatalf("cancel inside the caller's transaction: run=%+v err=%v", cancelled, err)
		}
		if err := tx.Rollback(h.scoped); err != nil {
			t.Fatalf("rollback: %v", err)
		}
		if left := h.run(runID); left.Status != "waiting" {
			t.Fatalf("after the rollback the run is %q, want it still waiting", left.Status)
		}
	})
}

// A business transaction that starts a process (an expense routed for
// approval) must get the run from the runner without a second transaction:
// the application pool refuses one while the context carries a transaction,
// which is how every submission used to lose its run. The run then exists
// only if the caller commits.
func TestProcessRunStart_TakesPartInTheCallersTransaction_Integration(t *testing.T) {
	h := newCallerTxHarness(t)
	recordID := "it-exp-" + uuid.NewString()
	input := map[string]any{
		"entity_type": "expense", "entity_id": recordID, "amount": 250000.0,
		"requester_role": "employee", "auto_approve": false,
	}
	t.Cleanup(func() {
		bypass := tenant.BypassContext(context.Background())
		_, _ = h.pool.Exec(bypass, `DELETE FROM logic_process_runs WHERE logic_key = $1 AND input->>'entity_id' = $2`, route.ApprovalRouteLogicKey, recordID)
		_, _ = h.pool.Exec(bypass, `DELETE FROM logic_executions WHERE logic_key = $1 AND input->>'entity_id' = $2`, route.ApprovalRouteLogicKey, recordID)
	})
	missing := func(runID string) bool {
		_, err := h.svc.GetLogicProcessRun(h.scoped, runID)
		return apperr.IsNotFound(err)
	}

	t.Run("rollback", func(t *testing.T) {
		tx, txCtx := h.begin()
		started, err := process.Start(txCtx, route.ApprovalRouteLogicKey, input, "")
		if err != nil {
			t.Fatalf("start inside the caller's transaction: %v", err)
		}
		if !missing(started.ID) {
			t.Fatal("the run is visible to other sessions before the caller commits")
		}
		if started.Status == "waiting" {
			// Releasing the run (no approval request was created for it) is
			// part of the same transaction.
			released, err := process.Cancel(txCtx, started.ID)
			if err != nil || released.Status != "cancelled" {
				t.Fatalf("release inside the caller's transaction: run=%+v err=%v", released, err)
			}
		}
		if err := tx.Rollback(h.scoped); err != nil {
			t.Fatalf("rollback: %v", err)
		}
		if !missing(started.ID) {
			t.Fatal("the run outlived the transaction that started it")
		}
	})

	t.Run("commit", func(t *testing.T) {
		tx, txCtx := h.begin()
		started, err := process.Start(txCtx, route.ApprovalRouteLogicKey, input, "")
		if err != nil {
			t.Fatalf("start inside the caller's transaction: %v", err)
		}
		if err := tx.Commit(h.scoped); err != nil {
			t.Fatalf("commit: %v", err)
		}
		stored := h.run(started.ID)
		if stored.Status != started.Status || stored.WaitNodeID != started.WaitNodeID {
			t.Fatalf("committed run status=%q wait step=%q, want what the start returned (%q, %q)",
				stored.Status, stored.WaitNodeID, started.Status, started.WaitNodeID)
		}
		if started.Status != "waiting" {
			t.Skipf("approval.route has no published graph that waits in this database (run status %q: %s); the wait-step link is not exercised", started.Status, started.Error)
		}
		if started.WaitNodeID == "" || started.WaitSignalName == "" {
			t.Fatalf("waiting run does not name its wait step: %+v", started)
		}
	})
}
