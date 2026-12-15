package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	workflowlogic "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/logic"
	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type queueFailurePool struct {
	emptyPool
	query string
}

func (p *queueFailurePool) Exec(_ context.Context, query string, _ ...any) (pgconn.CommandTag, error) {
	p.query = query
	return pgconn.NewCommandTag("UPDATE 0"), nil
}

func TestEnqueueAsyncProcessRun_WithoutWorkerFailsMissingRunQuietly(t *testing.T) {
	svc := newUnitService()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c"})
	svc.enqueueAsyncProcessRun(ctx, "missing-run")
}

func TestEnqueueAsyncProcessRun_OnlyFailsPendingRun(t *testing.T) {
	pool := &queueFailurePool{}
	svc := &Service{repo: NewRepository(pool)}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c"})
	svc.enqueueAsyncProcessRun(ctx, "run-1")
	if !strings.Contains(pool.query, "status = 'pending'") {
		t.Fatalf("queue failure must only update a pending run: %q", pool.query)
	}
}

func TestUpdateClaimedLogicProcessRun_RequiresCurrentLease(t *testing.T) {
	pool := &queueFailurePool{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t", CompanyID: "c"})
	rec := &workflowrepo.ProcessRunRecord{ID: "run-1", Status: "success", UpdatedAt: time.Now()}
	saved, err := NewRepository(pool).UpdateClaimedLogicProcessRun(ctx, rec, rec.UpdatedAt.Add(-time.Second))
	if err != nil || saved {
		t.Fatalf("stale lease update: saved=%v err=%v", saved, err)
	}
	if !strings.Contains(pool.query, "status = 'running' AND updated_at = $14") {
		t.Fatalf("terminal write must check the running lease: %q", pool.query)
	}
}

// waitingRunRepo serves one waiting run and refuses to store a signal.
type waitingRunRepo struct {
	logicsvc.Repository
	run logicsvc.ProcessRunRecord
}

func (r waitingRunRepo) GetLogicProcessRunForUpdate(context.Context, string) (*logicsvc.ProcessRunRecord, error) {
	run := r.run
	return &run, nil
}

func (r waitingRunRepo) GetLogicProcessRun(context.Context, string) (*logicsvc.ProcessRunRecord, error) {
	run := r.run
	return &run, nil
}

func (waitingRunRepo) UpdateLogicProcessRun(context.Context, *logicsvc.ProcessRunRecord) error {
	return errors.New("the signal was accepted")
}

// A signal request crosses two delegates between the HTTP handler and the
// logic service. The wait step it names must arrive with it: dropped on the
// way, a repeated decision would be accepted for the run's next wait step.
func TestSignalRequestKeepsItsWaitStepAcrossTheDelegates(t *testing.T) {
	repo := waitingRunRepo{run: logicsvc.ProcessRunRecord{
		ID: "run-1", Status: "waiting", WaitNodeID: "level-2", WaitSignalName: "approval.decision",
		NodeOutputs: map[string]map[string]any{},
	}}
	svc := &Service{logic: logicsvc.NewService(repo, logicsvc.Hooks{
		WithTx: func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
	})}

	_, err := (&logicServiceAdapter{svc: svc}).SignalLogicProcess(context.Background(), "run-1", workflowlogic.SignalLogicProcessRequest{
		SignalName: "approval.decision", WaitNodeID: "level-1", Payload: map[string]any{"decision": "approved"},
	})
	if !apperr.IsConflict(err) {
		t.Fatalf("signal for an earlier wait step: err=%v, want a conflict", err)
	}
}

// A run of the approval routing rule waits for the decision on its approval
// request. Answering it from the runs page let any rule editor approve a
// request they submitted, past the inbox's requester and approver checks,
// and left the request pending: such a signal is refused.
func TestSignalRefusedForApprovalRouteRuns(t *testing.T) {
	repo := waitingRunRepo{run: logicsvc.ProcessRunRecord{
		ID: "run-1", LogicKey: route.ApprovalRouteLogicKey, Status: "waiting", WaitNodeID: "wait",
		WaitSignalName: "approval.decision", NodeOutputs: map[string]map[string]any{},
	}}
	svc := &Service{logic: logicsvc.NewService(repo, logicsvc.Hooks{
		WithTx: func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
	})}
	_, err := (&logicServiceAdapter{svc: svc}).SignalLogicProcess(context.Background(), "run-1", workflowlogic.SignalLogicProcessRequest{
		SignalName: "approval.decision", WaitNodeID: "wait", Payload: map[string]any{"decision": "approved"},
	})
	if !apperr.IsForbidden(err) {
		t.Fatalf("signal to an approval.route run: err=%v, want forbidden", err)
	}
}
