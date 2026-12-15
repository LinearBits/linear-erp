package workflowsvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wfhttp "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/http"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// executingRows seeds n runs of the tenant that are executing right now.
func executingRows(repo *memoryRepo, tenantID string, n int) {
	repo.mu.Lock()
	defer repo.mu.Unlock()
	for i := 0; i < n; i++ {
		id := tenantID + "-busy-" + string(rune('a'+i))
		repo.executions[id] = &wftypes.WorkflowExecution{
			ID: id, WorkflowID: "wf-1", Status: wftypes.StatusExecuting, Mode: wftypes.ExecutionModeManual,
			TenantID: tenantID, CompanyID: runCompany, CreatedAt: time.Now(), UpdatedAt: time.Now(),
			Input: &wftypes.RunInput{},
		}
	}
}

// One workspace cannot occupy the whole engine: a start over its cap is
// refused with 429 and leaves a skipped run that says why, with its
// idempotency key released so the caller's retry starts a run.
func TestRunStartOverTheTenantCapIsRefusedAndRecorded(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, repo := newRunService(executor)
	executingRows(repo, runTenant, maxTenantConcurrentRuns)

	env := nodes.Env{HTTPTrigger: &wfhttp.HTTPTriggerData{Method: "POST"}, Parameters: map[string]any{idempotencyParam: "hook-1"}}
	_, err := svc.ExecuteTrigger(systemCtx(), "wf-1", env)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Status != 429 {
		t.Fatalf("start over the cap: %v, want 429", err)
	}
	if executor.calls() != 0 {
		t.Fatal("a refused run must not execute")
	}
	repo.mu.Lock()
	var skipped *wftypes.WorkflowExecution
	for _, e := range repo.executions {
		if e.Status == wftypes.StatusSkipped {
			skipped = e
		}
	}
	repo.mu.Unlock()
	if skipped == nil {
		t.Fatal("the refused start left no skipped run")
	}
	if !strings.Contains(skipped.Error, "Skipped: 10 workflow runs were already in progress") || skipped.DeduplicationKey != "" || skipped.EndedAt == nil {
		t.Fatalf("skipped run = status %q error %q key %q endedAt %v", skipped.Status, skipped.Error, skipped.DeduplicationKey, skipped.EndedAt)
	}

	// Another workspace is not held back by this one's load.
	repo.workflows["wf-2"] = &wftypes.Workflow{ID: "wf-2", Name: "Other tenant", Enabled: true, CreatedBy: runOwner,
		Nodes: []wftypes.Node{{ID: "n1", Type: "receive-erp-event"}}, UpdatedAt: runWorkflowVersion}
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t2", CompanyID: "c2"})
	if _, err := svc.ExecuteTrigger(other, "wf-2", nodes.Env{}); err != nil {
		t.Fatalf("another tenant's start: %v", err)
	}
	if executor.calls() != 1 {
		t.Fatalf("executor calls = %d, want the other tenant's run", executor.calls())
	}
}

// The queue serves tenants fairly: the oldest row of the tenant with the
// fewest runs executing is claimed first, and a tenant at the cap is passed
// over until one of its runs finishes.
func TestEventQueueClaimIsFairAcrossTenants(t *testing.T) {
	repo := newMemoryRepo()
	ctx := context.Background()
	queued := func(id, tenantID string, at time.Time) {
		repo.executions[id] = &wftypes.WorkflowExecution{
			ID: id, WorkflowID: "wf", Status: wftypes.StatusSubmitted, Mode: wftypes.ExecutionModeEvent,
			TenantID: tenantID, CompanyID: "c", CreatedAt: at, UpdatedAt: at,
			Input: &wftypes.RunInput{EventTrigger: json.RawMessage(`{"eventType":"sale.created"}`)},
		}
	}
	base := time.Now()
	queued("busy-old", "busy", base)
	queued("quiet-new", "quiet", base.Add(time.Second))
	executingRows(repo, "busy", 2)

	first, err := repo.ClaimEventTriggerExecution(ctx, maxTenantConcurrentRuns)
	if err != nil || first == nil || first.ID != "quiet-new" {
		t.Fatalf("first claim = %+v (err %v), want the quiet tenant's row although it is newer", first, err)
	}
	second, err := repo.ClaimEventTriggerExecution(ctx, maxTenantConcurrentRuns)
	if err != nil || second == nil || second.ID != "busy-old" {
		t.Fatalf("second claim = %+v (err %v), want the busy tenant's row once the quiet one is served", second, err)
	}

	queued("capped-row", "capped", base)
	executingRows(repo, "capped", maxTenantConcurrentRuns)
	if next, err := repo.ClaimEventTriggerExecution(ctx, maxTenantConcurrentRuns); err != nil || next != nil {
		t.Fatalf("a tenant at the cap must be passed over, got %+v (err %v)", next, err)
	}
	if n, _ := repo.CountExecutingRuns(ctx, "capped"); n != maxTenantConcurrentRuns {
		t.Fatalf("executing count = %d", n)
	}
}

// A cron tick the scheduler could not start leaves a skipped run of the
// workflow with the reason, so the runs page shows it.
func TestRecordSkippedScheduledRunLeavesATrace(t *testing.T) {
	svc, repo := newRunService(&scriptedExecutor{})
	fireAt := time.Date(2026, 10, 11, 9, 0, 0, 0, time.UTC)
	if err := svc.RecordSkippedScheduledRun(systemCtx(), "wf-1", fireAt, "Skipped: still running"); err != nil {
		t.Fatal(err)
	}
	var skipped *wftypes.WorkflowExecution
	for _, e := range repo.executions {
		skipped = e
	}
	if skipped == nil || skipped.Status != wftypes.StatusSkipped || skipped.Mode != wftypes.ExecutionModeSchedule ||
		skipped.Error != "Skipped: still running" || skipped.WorkflowName != "Order follow-up" || skipped.EndedAt == nil {
		t.Fatalf("skipped run = %+v", skipped)
	}
	if skipped.Input == nil || skipped.Input.TriggerKind != wftypes.TriggerKindSchedule || skipped.Input.Parameters["scheduledAt"] != "2026-10-11T09:00:00Z" {
		t.Fatalf("skipped run input = %+v", skipped.Input)
	}
	if err := svc.RecordSkippedScheduledRun(systemCtx(), "missing", fireAt, "x"); err == nil {
		t.Fatal("an unknown workflow cannot be given a skipped run")
	}
}

// An event dropped by the loop guard leaves one skipped run per workflow it
// would have started, keyed by the event, so a redelivery records nothing twice.
func TestRecordSkippedERPTriggerIsIdempotent(t *testing.T) {
	svc, repo := newRunService(&scriptedExecutor{})
	trigger := nodes.ERPTriggerData{EventType: "sale.created", TenantID: runTenant, CompanyID: runCompany, EntityID: "sale-1"}
	for i := 0; i < 2; i++ {
		if err := svc.RecordSkippedERPTrigger(systemCtx(), "wf-1", trigger, "sale.created:sale-1:wf-1:ts", "Skipped to stop a loop"); err != nil {
			t.Fatal(err)
		}
	}
	if len(repo.executions) != 1 {
		t.Fatalf("executions = %d, want one skipped run for two deliveries", len(repo.executions))
	}
	for _, e := range repo.executions {
		if e.Status != wftypes.StatusSkipped || e.Mode != wftypes.ExecutionModeEvent || e.DeduplicationKey != "sale.created:sale-1:wf-1:ts" ||
			e.Error != "Skipped to stop a loop" || !e.Input.Queued() {
			t.Fatalf("skipped run = %+v input %+v", e, e.Input)
		}
	}
	if err := svc.RecordSkippedERPTrigger(systemCtx(), "wf-1", trigger, "", "x"); err == nil {
		t.Fatal("a skipped event run needs the event's deduplication key")
	}
}
