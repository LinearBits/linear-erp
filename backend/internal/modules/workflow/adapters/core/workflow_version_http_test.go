package core

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// A write that does not say which version it is based on would overwrite a
// newer save without anyone noticing; the API refuses it before the service
// is reached.
func TestWorkflowWrites_HTTP_RequireVersion(t *testing.T) {
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		call   func(*HTTP, http.ResponseWriter, *http.Request)
	}{
		{
			name: "update", method: http.MethodPut, path: "/workflows/wf-1", body: `{"name":"Renamed"}`,
			call: (*HTTP).UpdateWorkflow,
		},
		{
			name: "set enabled", method: http.MethodPatch, path: "/workflows/wf-1/enabled", body: `{"enabled":true}`,
			call: (*HTTP).SetEnabled,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockWorkflowCRUDSvc{}
			h := newWorkflowHTTPTest(t, svc)
			rec := httptest.NewRecorder()
			tc.call(h, rec, withChiURLParam(adminWorkflowHTTPRequest(tc.method, tc.path, tc.body), "id", "wf-1"))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), "version is required") {
				t.Fatalf("body does not say what is missing: %s", rec.Body.String())
			}
			if svc.updated != nil || svc.enabled != nil {
				t.Fatal("the write reached the service without a version")
			}
		})
	}
}

func TestListWorkflows_HTTP_MetaReportsTheRequestedPageSize(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{count: 41, workflows: []wftypes.Workflow{{ID: "wf-41", Name: "Last"}}}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	h.ListWorkflows(rec, adminWorkflowHTTPRequest(http.MethodGet, "/workflows?page=3&size=20", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var wrapper struct {
		Data wftypes.ListWorkflowsResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapper); err != nil {
		t.Fatalf("decode: %v", err)
	}
	// A short last page must still report the page size, or the client
	// computes the wrong page count from total/size.
	if want := (wftypes.ListWorkflowsMeta{Total: 41, Page: 3, Size: 20}); wrapper.Data.Meta != want {
		t.Fatalf("meta = %+v, want %+v", wrapper.Data.Meta, want)
	}
}
