package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var errBareNotFound = errors.New("workflow: not found")

// missingSvc answers every lookup with err.
type missingSvc struct {
	stubWorkflowCoreSvc
	err error
}

func (m missingSvc) GetWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	return nil, m.err
}

func (m missingSvc) GetExecution(context.Context, string) (*wftypes.WorkflowExecution, error) {
	return nil, m.err
}

func (m missingSvc) RetryExecution(context.Context, string, wftypes.RetryExecutionRequest) (*wftypes.WorkflowExecution, error) {
	return nil, m.err
}

func (m missingSvc) CancelExecution(context.Context, string) (bool, error) { return false, m.err }

func (m missingSvc) GetWorkflowSchedule(context.Context, string) (*wftypes.WorkflowSchedule, error) {
	return nil, m.err
}

func (m missingSvc) RunNode(context.Context, string, wftypes.RunNodeRequest) (*wftypes.NodeExecution, error) {
	return nil, m.err
}

func (m missingSvc) DeleteFeedback(context.Context, string) error { return m.err }

func notFoundMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if rec.Code != http.StatusNotFound || body.Error.Code != string(apperr.CodeNotFound) {
		t.Fatalf("status=%d body=%s, want a 404 not_found", rec.Code, rec.Body.String())
	}
	return body.Error.Message
}

// Every missing record used to be reported as "workflow not found", whatever
// was missing. A bare repository not-found is now named after what the
// endpoint serves.
func TestCoreHandlers_NameTheMissingResource(t *testing.T) {
	h := newWorkflowHTTPTest(t, missingSvc{err: errBareNotFound})
	h.deps.ErrNotFound = errBareNotFound

	tests := []struct {
		name    string
		handler http.HandlerFunc
		method  string
		body    string
		want    string
	}{
		{"workflow", h.GetWorkflow, http.MethodGet, "", "workflow not found"},
		{"execution", h.GetExecution, http.MethodGet, "", "execution not found"},
		{"retry", h.RetryExecution, http.MethodPost, "", "execution not found"},
		{"cancel", h.CancelExecution, http.MethodPost, "", "execution not found"},
		{"schedule", h.GetWorkflowSchedule, http.MethodGet, "", "workflow schedule not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tc.handler(rec, withChiURLParam(adminWorkflowHTTPRequest(tc.method, "/", tc.body), "id", "missing"))
			if got := notFoundMessage(t, rec); got != tc.want {
				t.Fatalf("message = %q, want %q", got, tc.want)
			}
		})
	}
}

// A typed not-found already says what is missing; it must reach the client
// as it is (run-node used to answer "workflow not found" for an unknown node).
func TestCoreHandlers_KeepTypedNotFoundMessages(t *testing.T) {
	typed := apperr.NotFound("workflow node", "n-9")
	h := newWorkflowHTTPTest(t, missingSvc{err: typed})
	h.deps.ErrNotFound = errBareNotFound

	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/", `{"nodeId":"n-9"}`), "id", "wf-1")
	h.RunNode(rec, req)
	if got := notFoundMessage(t, rec); got != typed.Message {
		t.Fatalf("message = %q, want %q", got, typed.Message)
	}

	rec = httptest.NewRecorder()
	h.GetExecution(rec, withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/", ""), "id", "e-1"))
	if got := notFoundMessage(t, rec); got != typed.Message {
		t.Fatalf("message = %q, want %q", got, typed.Message)
	}
}
