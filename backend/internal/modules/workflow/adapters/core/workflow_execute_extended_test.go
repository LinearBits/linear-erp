package core

import (
	"net/http"
	"net/http/httptest"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestRunNode_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowRunNodeSvc{
		nodeExec: &wftypes.NodeExecution{NodeID: "n1", Status: "success", Outputs: map[string]any{"ok": true}},
	}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/run-node", `{"nodeId":"n1","inputs":{"x":1}}`), "id", "wf-1")
	h.RunNode(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !svc.runNodeCalled {
		t.Fatal("expected RunNode to be called")
	}
}

func TestRunNode_HTTP_MissingWorkflowID(t *testing.T) {
	svc := &mockWorkflowRunNodeSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := adminWorkflowHTTPRequest(http.MethodPost, "/workflows//run-node", `{"nodeId":"n1","inputs":{}}`)
	h.RunNode(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !svc.runNodeCalled {
		t.Fatal("expected RunNode with empty workflow id")
	}
}

func TestExecute_HTTP_Forbidden(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(cashierWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/execute", `{}`), "id", "wf-1")
	h.Execute(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
