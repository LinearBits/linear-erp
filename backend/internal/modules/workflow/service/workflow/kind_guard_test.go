package workflowsvc

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func storeLogicRule(h *lifecycleHarness) *wftypes.Workflow {
	rule := &wftypes.Workflow{ID: "rule-1", Name: "Credit limit", Kind: "logic", CreatedBy: "owner-1"}
	h.repo.workflows[rule.ID] = rule
	return rule
}

// The service's update path is not a way to turn an automation into a logic
// rule (or back): whoever calls it, HTTP handler or not.
func TestStoreWorkflowUpdateRefusesToMoveARowBetweenAutomationAndLogic(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	wf, err := h.svc.CreateWorkflow(ctx, scheduledRequest("*/5 * * * *"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = h.svc.StoreWorkflowUpdate(ctx, wf.ID, wftypes.UpdateWorkflowRequest{Name: "w", Kind: "logic"})
	if !apperr.IsBadRequest(err) || h.repo.workflows[wf.ID].Kind == "logic" {
		t.Fatalf("automation -> logic err = %v, kind %q", err, h.repo.workflows[wf.ID].Kind)
	}
	if _, err := h.svc.StoreWorkflowUpdate(ctx, wf.ID, wftypes.UpdateWorkflowRequest{Name: "w", Kind: "workflow"}); err != nil {
		t.Fatalf("an automation kind stays an automation: %v", err)
	}

	rule := storeLogicRule(h)
	h.svc.cfg.MayChange = func(context.Context, *wftypes.Workflow) error { return nil }
	_, err = h.svc.StoreWorkflowUpdate(ctx, rule.ID, wftypes.UpdateWorkflowRequest{Name: "w", Kind: "automation"})
	if !apperr.IsBadRequest(err) || h.repo.workflows[rule.ID].Kind != "logic" {
		t.Fatalf("logic -> automation err = %v, kind %q", err, h.repo.workflows[rule.ID].Kind)
	}
}

// Without a host rule to say who may change a logic rule, its row is not
// changed; with one, the rule decides for logic rows as for automations.
func TestLogicRuleChangesFailClosed(t *testing.T) {
	h := newLifecycleHarness(0)
	ctx := lifecycleCtx("owner-1")
	rule := storeLogicRule(h)

	if _, err := h.svc.StoreWorkflowUpdate(ctx, rule.ID, wftypes.UpdateWorkflowRequest{Name: "renamed"}); !apperr.IsForbidden(err) {
		t.Fatalf("update err = %v, want forbidden", err)
	}
	if _, err := h.svc.SetEnabled(ctx, rule.ID, true, nil); !apperr.IsForbidden(err) {
		t.Fatalf("enable err = %v, want forbidden", err)
	}
	if err := h.svc.DeleteWorkflow(ctx, rule.ID); !apperr.IsForbidden(err) {
		t.Fatalf("delete err = %v, want forbidden", err)
	}
	if got := h.repo.workflows[rule.ID]; got == nil || got.Name != "Credit limit" || got.Enabled {
		t.Fatalf("logic row changed: %+v", got)
	}

	var asked *wftypes.Workflow
	h.svc.cfg.MayChange = func(_ context.Context, wf *wftypes.Workflow) error {
		asked = wf
		return apperr.Forbidden("no")
	}
	if err := h.svc.DeleteWorkflow(ctx, rule.ID); !apperr.IsForbidden(err) || asked == nil || asked.ID != rule.ID {
		t.Fatalf("delete err = %v, host rule asked about %+v", err, asked)
	}
}

// A logic rule is evaluated by the logic engine, never run as a workflow.
func TestALogicRuleIsNotRunAsAWorkflow(t *testing.T) {
	executor := &scriptedExecutor{}
	svc, repo := newRunService(executor)
	repo.workflows["wf-1"].Kind = "logic"

	if _, err := svc.ExecuteAsync(userCtx(), "wf-1", nil); !apperr.IsBadRequest(err) {
		t.Fatalf("execute err = %v, want bad request", err)
	}
	if _, err := svc.ExecuteTestAsync(userCtx(), "wf-1", nil); !apperr.IsBadRequest(err) {
		t.Fatalf("test run err = %v, want bad request", err)
	}
	if _, err := svc.ExecuteTrigger(systemCtx(), "wf-1", nodes.Env{ERPTrigger: saleCreated()}); !apperr.IsBadRequest(err) {
		t.Fatalf("trigger err = %v, want bad request", err)
	}
	if _, err := svc.RunNode(userCtx(), "wf-1", wftypes.RunNodeRequest{NodeID: "n1"}); !apperr.IsBadRequest(err) {
		t.Fatalf("run-node err = %v, want bad request", err)
	}
	waitForRuns(t, svc)
	if executor.calls() != 0 || len(repo.executions) != 0 {
		t.Fatalf("executor calls %d, runs stored %d: want none", executor.calls(), len(repo.executions))
	}
}
