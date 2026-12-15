package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A logic rule's draft row is not owner-guarded like an automation: written
// through the automation routes, an edit-only caller could rewrite it, or
// flip it into an automation that runs as the rule's creator.
func TestAutomationWrites_HTTP_RefuseLogicRules(t *testing.T) {
	cases := []struct {
		name   string
		method string
		body   string
		call   func(*HTTP, http.ResponseWriter, *http.Request)
	}{
		{"update", http.MethodPut, `{"name":"x","kind":"automation","trigger":"schedule","version":"2026-10-04T00:00:00Z"}`, (*HTTP).UpdateWorkflow},
		{"set enabled", http.MethodPatch, `{"enabled":true,"version":"2026-10-04T00:00:00Z"}`, (*HTTP).SetEnabled},
		{"delete", http.MethodDelete, "", (*HTTP).DeleteWorkflow},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockWorkflowCRUDSvc{wf: &wftypes.Workflow{ID: "rule-1", Kind: "logic", LogicKey: "pricing"}}
			h := newWorkflowHTTPTest(t, svc)
			rec := httptest.NewRecorder()
			tc.call(h, rec, withChiURLParam(adminWorkflowHTTPRequest(tc.method, "/workflows/rule-1", tc.body), "id", "rule-1"))

			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "logic rule") {
				t.Fatalf("status = %d, want 400 naming the logic rule; body=%s", rec.Code, rec.Body.String())
			}
			if svc.updated != nil || svc.enabled != nil || svc.deletedID != "" {
				t.Fatal("the write reached the service")
			}
		})
	}
}

func TestAutomationWrites_HTTP_RefuseNonAutomationKind(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{wf: &wftypes.Workflow{ID: "wf-1", Kind: "automation"}}
	h := newWorkflowHTTPTest(t, svc)

	rec := httptest.NewRecorder()
	h.UpdateWorkflow(rec, withChiURLParam(adminWorkflowHTTPRequest(http.MethodPut, "/workflows/wf-1",
		`{"name":"x","kind":"logic","version":"2026-10-04T00:00:00Z"}`), "id", "wf-1"))
	if rec.Code != http.StatusBadRequest || svc.updated != nil {
		t.Fatalf("update to kind logic: status=%d updated=%v", rec.Code, svc.updated != nil)
	}

	rec = httptest.NewRecorder()
	h.CreateWorkflow(rec, adminWorkflowHTTPRequest(http.MethodPost, "/workflows", `{"name":"x","kind":"logic"}`))
	if rec.Code != http.StatusBadRequest || svc.created != nil {
		t.Fatalf("create kind logic: status=%d created=%v", rec.Code, svc.created != nil)
	}
}

func TestAutomationWrites_HTTP_AllowAutomations(t *testing.T) {
	for _, kind := range []string{"", "workflow", "automation"} {
		svc := &mockWorkflowCRUDSvc{wf: &wftypes.Workflow{ID: "wf-1", Kind: kind}}
		h := newWorkflowHTTPTest(t, svc)
		rec := httptest.NewRecorder()
		h.UpdateWorkflow(rec, withChiURLParam(adminWorkflowHTTPRequest(http.MethodPut, "/workflows/wf-1",
			`{"name":"x","kind":"`+kind+`","version":"2026-10-04T00:00:00Z"}`), "id", "wf-1"))
		if rec.Code != http.StatusOK || svc.updated == nil {
			t.Fatalf("kind %q: status=%d body=%s", kind, rec.Code, rec.Body.String())
		}
	}
}
