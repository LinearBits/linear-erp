package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type mockWorkflowGetErrSvc struct {
	stubWorkflowCoreSvc
}

func (mockWorkflowGetErrSvc) GetWorkflow(_ context.Context, _ string) (*wftypes.Workflow, error) {
	return nil, apperr.NotFound("workflow", "wf-missing")
}

type mockWorkflowListPaginationSvc struct {
	mockWorkflowCRUDSvc
	listPage int
	listSize int
}

func (m *mockWorkflowListPaginationSvc) ListWorkflows(_ context.Context, page, size int) ([]wftypes.Workflow, error) {
	m.listPage, m.listSize = page, size
	return []wftypes.Workflow{{ID: "wf-1", Name: "Only"}}, nil
}

func TestListWorkflows_HTTP_InvalidPagination(t *testing.T) {
	svc := &mockWorkflowListPaginationSvc{mockWorkflowCRUDSvc: mockWorkflowCRUDSvc{count: 1}}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	h.ListWorkflows(rec, adminWorkflowHTTPRequest(http.MethodGet, "/workflows?page=abc&size=xyz", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if svc.listPage != 1 || svc.listSize != 20 {
		t.Fatalf("expected defaults page=1 size=20, got page=%d size=%d", svc.listPage, svc.listSize)
	}

	rec = httptest.NewRecorder()
	h.ListWorkflows(rec, adminWorkflowHTTPRequest(http.MethodGet, "/workflows?page=-2&size=999", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("oversized size: status=%d", rec.Code)
	}
	if svc.listPage != 1 || svc.listSize != 200 {
		t.Fatalf("expected capped size=200, got page=%d size=%d", svc.listPage, svc.listSize)
	}
}

func TestGetWorkflow_HTTP_NotFound(t *testing.T) {
	h := newWorkflowHTTPTest(t, mockWorkflowGetErrSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/workflows/wf-missing", ""), "id", "wf-missing")
	h.GetWorkflow(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestSetEnabled_HTTP_InvalidBody(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPatch, "/workflows/wf-1/enabled", `{`), "id", "wf-1")
	h.SetEnabled(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteWorkflow_HTTP_ForbiddenForCashier(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(cashierWorkflowHTTPRequest(http.MethodDelete, "/workflows/wf-1", ""), "id", "wf-1")
	h.DeleteWorkflow(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
