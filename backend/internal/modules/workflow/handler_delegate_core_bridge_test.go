package workflow

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestCoreServiceBridge_AllMethods(t *testing.T) {
	bridge := &coreServiceBridge{svc: newDelegateTestHandler(t, txPool{&delegateWorkflowPool{count: 1}}).svc()}
	ctx := extendedDelegateCtx()

	if _, err := bridge.PreviewExpression(ctx, wftypes.ExpressionPreviewRequest{Expression: "2+2"}); err != nil {
		t.Fatalf("PreviewExpression: %v", err)
	}
	_ = bridge.EnvForContext(ctx)
	if _, err := bridge.ListExecutions(ctx, wftypes.ExecutionListFilter{WorkflowID: "wf-1", Page: 1, Size: 10}); err != nil {
		t.Fatalf("ListExecutions: %v", err)
	}
	_, _ = bridge.GetExecution(ctx, "exec-1")
	_, _ = bridge.GetEndpointTrigger(ctx, "wf-1")
	_, _ = bridge.ExecuteNode(ctx, wftypes.ExecuteNodeRequest{})
	_, _ = bridge.RunNode(ctx, "wf-1", wftypes.RunNodeRequest{})
	_, _ = bridge.ExecuteNodeByType(ctx, "noop", map[string]any{})
	_, _ = bridge.SetEnabled(ctx, "wf-1", true, nil)
	_ = bridge.DeleteWorkflow(ctx, "wf-missing")
}

// The toggle goes through the same path as a save: the flag is written with
// the version it is based on, and the workflow's trigger rows are reconciled
// in the same transaction.
func TestHandlerDelegate_SetEnabled_HTTP(t *testing.T) {
	pool := &versionedWorkflowPool{}
	h := newDelegateTestHandler(t, txPool{pool})
	toggle := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.SetEnabled(rec, withDelegateParams(
			delegateAdminRequest(http.MethodPatch, "/tenants/t1/workflows/wf-1/enabled", body),
			"tenantId", "t1", "id", "wf-1",
		))
		return rec
	}

	if rec := toggle(`{"enabled":true}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("toggle without a version: status=%d body=%s, want 400", rec.Code, rec.Body.String())
	}
	if rec := toggle(`{"enabled":true,"version":"2026-10-05T07:00:00Z"}`); rec.Code != http.StatusConflict {
		t.Fatalf("toggle based on a stale version: status=%d body=%s, want 409", rec.Code, rec.Body.String())
	} else if !strings.Contains(rec.Body.String(), `"version":"2026-10-05T08:00:00.123456Z"`) {
		t.Fatalf("the conflict does not name the current version: %s", rec.Body.String())
	}
	if len(pool.execs) != 0 {
		t.Fatalf("a refused toggle wrote to the database: %v", pool.execs)
	}

	rec := toggle(`{"enabled":true,"version":"2026-10-05T08:00:00.123456Z"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !pool.wrote("UPDATE workflows SET enabled") || !pool.wrote("DELETE FROM workflow_scheduled_triggers") {
		t.Fatalf("the toggle did not write the flag and reconcile the trigger rows: %v", pool.execs)
	}
}

func TestHandlerDelegate_ListExecutions_HTTP(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	rec := httptest.NewRecorder()
	req := withDelegateParams(
		delegateAdminRequest(http.MethodGet, "/tenants/t1/workflows/wf-1/executions", ""),
		"tenantId", "t1", "id", "wf-1",
	)
	h.ListExecutions(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlerDelegate_CoreService(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	if h.coreService() == nil {
		t.Fatal("expected core service bridge")
	}
}

func TestHandlerDelegate_CheckPluginEnabledViaCoreHTTP(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	c := h.coreHTTP()
	if c == nil {
		t.Fatal("expected core HTTP")
	}
}
