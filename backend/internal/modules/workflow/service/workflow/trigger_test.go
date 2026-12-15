package workflowsvc

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfexec "github.com/LinearBits/linear-erp/internal/modules/workflow/orchestration/execution"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubGraphExecutor struct{}

func (stubGraphExecutor) ExecuteWithEnv(_ context.Context, _ *wftypes.Workflow, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
	return &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, nil
}

func (stubGraphExecutor) ExecuteNodeInWorkflow(context.Context, *wftypes.Workflow, wfexec.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	return &wftypes.NodeExecution{}, nil
}

func (stubGraphExecutor) BaseEnv() nodes.Env { return nodes.Env{} }

type countingGraphExecutor struct {
	stubGraphExecutor
	calls atomic.Int32
}

func (e *countingGraphExecutor) ExecuteWithEnv(_ context.Context, _ *wftypes.Workflow, _ nodes.Env) (*wftypes.WorkflowExecution, error) {
	e.calls.Add(1)
	return &wftypes.WorkflowExecution{Status: wftypes.StatusCompleted}, nil
}

func TestExecuteTrigger_DisabledReturns503(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Enabled: false, CreatedBy: "owner-1"}
	svc := New(Config{Repo: repo, Exec: stubGraphExecutor{}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	_, err := svc.ExecuteTrigger(ctx, "wf-1", nodes.Env{})
	if err == nil {
		t.Fatal("expected error for disabled workflow")
	}
	var app *apperr.AppError
	if !errors.As(err, &app) || app.Status != 503 {
		t.Fatalf("expected 503, got %#v", err)
	}
}

func TestExecuteTrigger_TestRunBypassesDisabled(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{
		ID:        "wf-1",
		Enabled:   false,
		CreatedBy: "owner-1",
		Nodes:     []wftypes.Node{{ID: "n1", Type: "manual-trigger"}},
	}
	svc := New(Config{Repo: repo, Exec: stubGraphExecutor{}})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	exec, err := svc.ExecuteTrigger(ctx, "wf-1", nodes.Env{TestRun: true})
	if err != nil {
		t.Fatalf("test run should bypass disabled: %v", err)
	}
	if exec.Mode != wftypes.ExecutionModeTest {
		t.Fatalf("mode=%q want test", exec.Mode)
	}
}

func TestExecuteTrigger_IdempotencyClaimPreventsDuplicateNodeRun(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Enabled: true, CreatedBy: "owner-1"}
	executor := &countingGraphExecutor{}
	svc := New(Config{Repo: repo, Exec: executor})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	env := nodes.Env{Parameters: map[string]any{"_idempotency_key": "auth.login.succeeded:user-1:wf-1:2026-09-02T10:00:00Z"}}

	first, err := svc.ExecuteTrigger(ctx, "wf-1", env)
	if err != nil {
		t.Fatalf("first trigger: %v", err)
	}
	second, err := svc.ExecuteTrigger(ctx, "wf-1", env)
	if err != nil {
		t.Fatalf("duplicate trigger: %v", err)
	}
	if first.ID != second.ID {
		t.Fatalf("duplicate execution id=%q want %q", second.ID, first.ID)
	}
	if got := executor.calls.Load(); got != 1 {
		t.Fatalf("executor calls=%d want 1", got)
	}
}

// The idempotency key a caller supplies (_idempotency_key) is not
// scoped by company. Two companies in the same tenant triggering the same
// workflow-adjacent event with the same key must each get their own
// execution instead of the second company's trigger silently failing or
// being swallowed as a "duplicate" of the first company's run.
func TestExecuteTrigger_IdempotencyKeyIsCompanyScoped(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Enabled: true, CreatedBy: "owner-1"}
	executor := &countingGraphExecutor{}
	svc := New(Config{Repo: repo, Exec: executor})
	env := nodes.Env{Parameters: map[string]any{"_idempotency_key": "auth.login.succeeded:user-1:wf-1:2026-09-02T10:00:00Z"}}

	ctxA := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "company-a"})
	ctxB := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "company-b"})

	execA, err := svc.ExecuteTrigger(ctxA, "wf-1", env)
	if err != nil {
		t.Fatalf("company-a trigger: %v", err)
	}
	execB, err := svc.ExecuteTrigger(ctxB, "wf-1", env)
	if err != nil {
		t.Fatalf("company-b trigger: %v", err)
	}
	if execA.ID == execB.ID {
		t.Fatalf("company-a and company-b got the same execution id %q, want distinct ids", execA.ID)
	}
	if got := executor.calls.Load(); got != 2 {
		t.Fatalf("executor calls=%d want 2 (one per company)", got)
	}

	// Retrying company-a's own key must still dedupe within company-a.
	again, err := svc.ExecuteTrigger(ctxA, "wf-1", env)
	if err != nil {
		t.Fatalf("company-a retry: %v", err)
	}
	if again.ID != execA.ID {
		t.Fatalf("company-a retry id=%q want %q", again.ID, execA.ID)
	}
	if got := executor.calls.Load(); got != 2 {
		t.Fatalf("executor calls=%d want 2 (retry should not re-execute)", got)
	}
}

func TestExecuteTrigger_IdempotencyKeyCannotReturnAnotherWorkflow(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Enabled: true, CreatedBy: "owner-1"}
	repo.workflows["wf-2"] = &wftypes.Workflow{ID: "wf-2", Enabled: true, CreatedBy: "owner-1"}
	executor := &countingGraphExecutor{}
	svc := New(Config{Repo: repo, Exec: executor})
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	env := nodes.Env{Parameters: map[string]any{"_idempotency_key": "shared-key"}}

	first, err := svc.ExecuteTrigger(ctx, "wf-1", env)
	if err != nil {
		t.Fatalf("first trigger: %v", err)
	}
	second, err := svc.ExecuteTrigger(ctx, "wf-2", env)
	if !apperr.IsConflict(err) || second != nil {
		t.Fatalf("second workflow got execution %+v, error %v; want conflict", second, err)
	}
	if first.WorkflowID != "wf-1" || executor.calls.Load() != 1 {
		t.Fatalf("first execution = %+v, calls = %d", first, executor.calls.Load())
	}
}

func TestAutomatedRunWithoutOwnerIsRefused(t *testing.T) {
	repo := newMemoryRepo()
	repo.workflows["wf-1"] = &wftypes.Workflow{ID: "wf-1", Enabled: true}
	svc := New(Config{Repo: repo, Exec: stubGraphExecutor{}})
	system := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	if _, err := svc.ExecuteTrigger(system, "wf-1", nodes.Env{}); !apperr.IsForbidden(err) {
		t.Fatalf("ExecuteTrigger: want forbidden, got %v", err)
	}
	if _, err := svc.ExecuteTriggerAsync(system, "wf-1", nodes.Env{}); !apperr.IsForbidden(err) {
		t.Fatalf("ExecuteTriggerAsync: want forbidden, got %v", err)
	}
	if _, err := svc.ExecuteAsync(system, "wf-1", nil); !apperr.IsForbidden(err) {
		t.Fatalf("ExecuteAsync: want forbidden, got %v", err)
	}
}
