package workflow

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandlerDelegate_RevisionsHTTP_Caches(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	first := h.revisionsHTTP()
	second := h.revisionsHTTP()
	if first == nil || second == nil {
		t.Fatal("expected revisions HTTP")
	}
	if first != second {
		t.Fatal("expected cached revisions HTTP handler")
	}
}

func TestHandlerDelegate_RevisionsHandlers_WithService(t *testing.T) {
	h := newDelegateTestHandler(t, &delegateWorkflowPool{})
	rec := httptest.NewRecorder()
	req := withDelegateParams(
		delegateAdminRequest(http.MethodGet, "/tenants/t1/logic/revisions/pending", ""),
		"tenantId", "t1",
	)
	h.ListPendingLogicRevisions(rec, req)
	if rec.Code == http.StatusInternalServerError {
		t.Fatalf("unexpected 500: %s", rec.Body.String())
	}
}
