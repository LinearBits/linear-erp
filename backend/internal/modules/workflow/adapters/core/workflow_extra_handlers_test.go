package core

// Additional workflow handler HTTP tests: permission guards and a nil
// execution.

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// --- permissions on SetEnabled ---

func TestSetEnabled_HTTP_ForbiddenForCashier(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(cashierWorkflowHTTPRequest(http.MethodPatch, "/workflows/wf-1/enabled", `{"enabled":true}`), "id", "wf-1")
	h.SetEnabled(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cashier should be forbidden, status=%d", rec.Code)
	}
}

// --- permissions on CreateWorkflow ---

func TestCreateWorkflow_HTTP_ForbiddenForCashier(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	h.CreateWorkflow(rec, cashierWorkflowHTTPRequest(http.MethodPost, "/workflows", `{"name":"test"}`))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cashier should be forbidden, status=%d", rec.Code)
	}
}

// --- GetExecution nil guard ---

func TestGetExecution_HTTP_NilExecution(t *testing.T) {
	svc := &mockWorkflowExecSvc{exec: nil}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/executions/exec-1", ""), "id", "exec-1")
	h.GetExecution(rec, req)
	// nil execution → 200 with null data is acceptable behavior
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// --- SyncBotTrigger validation ---
