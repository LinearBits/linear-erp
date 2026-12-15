package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type mockWorkflowTriggerSvc struct {
	stubWorkflowCoreSvc
	endpointRow *WorkflowTriggerRow
	hidden      bool
}

func triggerRow(kind string) *WorkflowTriggerRow {
	now := time.Now().UTC().Truncate(time.Second)
	row := &WorkflowTriggerRow{
		WorkflowID: "wf-1",
		Active:     true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if kind == "endpoint" {
		row.EndpointID = "ep-1"
	}
	return row
}

// GetWorkflow is what the caller may see: hidden simulates another user's
// private workflow.
func (m *mockWorkflowTriggerSvc) GetWorkflow(_ context.Context, id string) (*wftypes.Workflow, error) {
	if m.hidden {
		return nil, apperr.NotFoundMsg("workflow record not found")
	}
	return &wftypes.Workflow{ID: id}, nil
}

func (m *mockWorkflowTriggerSvc) GetEndpointTrigger(_ context.Context, _ string) (*WorkflowTriggerRow, error) {
	if m.endpointRow != nil {
		return m.endpointRow, nil
	}
	return triggerRow("endpoint"), nil
}

func TestGetEndpointTrigger_HTTP_Success(t *testing.T) {
	h := newWorkflowHTTPTest(t, &mockWorkflowTriggerSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/workflows/wf-1/triggers/endpoint", ""), "id", "wf-1")
	h.GetEndpointTrigger(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestTriggerBindings_RequireSightOfTheWorkflow(t *testing.T) {
	routes := map[string]struct {
		method, body string
		call         func(*HTTP) http.HandlerFunc
	}{
		"get endpoint": {http.MethodGet, "", func(h *HTTP) http.HandlerFunc { return h.GetEndpointTrigger }},
	}
	for name, route := range routes {
		t.Run(name, func(t *testing.T) {
			svc := &mockWorkflowTriggerSvc{hidden: true}
			h := newWorkflowHTTPTest(t, svc)
			rec := httptest.NewRecorder()
			route.call(h)(rec, withChiURLParam(adminWorkflowHTTPRequest(route.method, "/workflows/wf-1/endpoint-trigger", route.body), "id", "wf-1"))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d body=%s, want 404", rec.Code, rec.Body.String())
			}
		})
	}
}
