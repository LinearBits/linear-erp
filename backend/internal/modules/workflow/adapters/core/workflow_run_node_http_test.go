package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type mockWorkflowRunNodeSvc struct {
	stubWorkflowCoreSvc
	runNodeCalled bool
	byTypeCalled  bool
	nodeExec      *wftypes.NodeExecution
}

func (m *mockWorkflowRunNodeSvc) RunNode(_ context.Context, _ string, _ wftypes.RunNodeRequest) (*wftypes.NodeExecution, error) {
	m.runNodeCalled = true
	if m.nodeExec != nil {
		return m.nodeExec, nil
	}
	return &wftypes.NodeExecution{NodeID: "n1", Status: "success"}, nil
}

func (m *mockWorkflowRunNodeSvc) ExecuteNodeByType(_ context.Context, _ string, _ map[string]any) (*wftypes.NodeExecution, error) {
	m.byTypeCalled = true
	if m.nodeExec != nil {
		return m.nodeExec, nil
	}
	return &wftypes.NodeExecution{NodeID: "noop", Status: "success"}, nil
}

func TestRunNode_HTTP_ByNodeType(t *testing.T) {
	svc := &mockWorkflowRunNodeSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/run-node", `{"nodeType":"noop","inputs":{}}`), "id", "wf-1")
	h.RunNode(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !svc.byTypeCalled {
		t.Fatal("expected ExecuteNodeByType")
	}
}

func TestRunNode_HTTP_ByNodeID(t *testing.T) {
	svc := &mockWorkflowRunNodeSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/run-node", `{"nodeId":"n1","inputs":{"x":1}}`), "id", "wf-1")
	h.RunNode(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !svc.runNodeCalled {
		t.Fatal("expected RunNode")
	}
}

func TestRunNode_HTTP_RequiresNodeIDOrType(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/run-node", `{}`), "id", "wf-1")
	h.RunNode(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}
