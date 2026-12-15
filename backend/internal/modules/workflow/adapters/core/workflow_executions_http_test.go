package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type mockWorkflowExecSvc struct {
	stubWorkflowCoreSvc
	executions []wftypes.WorkflowExecution
	total      int
	filter     wftypes.ExecutionListFilter
	listed     bool
	exec       *wftypes.WorkflowExecution
	cancelled  bool
	retried    bool
	// retryRequest is the body the retry handler decoded.
	retryRequest wftypes.RetryExecutionRequest
}

func (m *mockWorkflowExecSvc) ListExecutions(_ context.Context, filter wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	m.filter, m.listed = filter, true
	return wftypes.ExecutionPage{Executions: m.executions, Total: m.total}, nil
}

func (m *mockWorkflowExecSvc) GetExecution(_ context.Context, _ string) (*wftypes.WorkflowExecution, error) {
	return m.exec, nil
}

func (m *mockWorkflowExecSvc) CancelExecution(_ context.Context, _ string) (bool, error) {
	m.cancelled = true
	return true, nil
}

func (m *mockWorkflowExecSvc) RetryExecution(_ context.Context, _ string, req wftypes.RetryExecutionRequest) (*wftypes.WorkflowExecution, error) {
	m.retryRequest = req
	m.retried = true
	if m.exec != nil {
		return m.exec, nil
	}
	return &wftypes.WorkflowExecution{ID: "exec-retry"}, nil
}

// The handler used to filter status and test runs out of the single page it
// had fetched and returned no total. It now hands every filter to the service
// (which applies them in SQL) and reports the total next to the page.
func TestListExecutions_HTTP_PassesFiltersAndReturnsTotal(t *testing.T) {
	svc := &mockWorkflowExecSvc{
		executions: []wftypes.WorkflowExecution{{ID: "e1", Status: "error", Mode: wftypes.ExecutionModeEvent}},
		total:      137,
	}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	h.ListExecutions(rec, adminWorkflowHTTPRequest(http.MethodGet, "/executions?workflowId=wf-1&status=ERROR&mode=Event&page=3&size=50", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	want := wftypes.ExecutionListFilter{WorkflowID: "wf-1", Status: "error", Mode: wftypes.ExecutionModeEvent, Page: 3, Size: 50}
	if svc.filter != want {
		t.Fatalf("filter = %+v, want %+v", svc.filter, want)
	}
	var wrapper struct {
		Data wftypes.ListExecutionsResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapper); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(wrapper.Data.Executions) != 1 || wrapper.Data.Meta != (wftypes.ListExecutionsMeta{Total: 137, Page: 3, Size: 50}) {
		t.Fatalf("response = %+v, want one execution and meta{137,3,50}", wrapper.Data)
	}
}

func TestListExecutions_HTTP_QueryDefaults(t *testing.T) {
	tests := []struct {
		query string
		want  wftypes.ExecutionListFilter
	}{
		{"", wftypes.ExecutionListFilter{Page: 1, Size: 20}},
		{"?includeTest=1", wftypes.ExecutionListFilter{IncludeTest: true, Page: 1, Size: 20}},
		{"?mode=test&size=9999", wftypes.ExecutionListFilter{Mode: wftypes.ExecutionModeTest, Page: 1, Size: 200}},
	}
	for _, tc := range tests {
		svc := &mockWorkflowExecSvc{}
		h := newWorkflowHTTPTest(t, svc)
		rec := httptest.NewRecorder()
		h.ListExecutions(rec, adminWorkflowHTTPRequest(http.MethodGet, "/executions"+tc.query, ""))
		if rec.Code != http.StatusOK || svc.filter != tc.want {
			t.Errorf("query %q: status=%d filter=%+v, want %+v", tc.query, rec.Code, svc.filter, tc.want)
		}
		var wrapper struct {
			Data struct {
				Executions []wftypes.WorkflowExecution `json:"executions"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &wrapper); err != nil || wrapper.Data.Executions == nil {
			t.Errorf("query %q: executions must be an empty array, body=%s", tc.query, rec.Body.String())
		}
	}
}

func TestListExecutions_HTTP_UnknownModeIsBadRequest(t *testing.T) {
	svc := &mockWorkflowExecSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	h.ListExecutions(rec, adminWorkflowHTTPRequest(http.MethodGet, "/executions?mode=cron", ""))
	if rec.Code != http.StatusBadRequest || svc.listed {
		t.Fatalf("status=%d listed=%v, want 400 without querying", rec.Code, svc.listed)
	}
}

func TestGetExecution_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowExecSvc{exec: &wftypes.WorkflowExecution{ID: "e1", Status: "running"}}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/executions/e1", ""), "id", "e1")
	h.GetExecution(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestCancelExecution_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowExecSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/executions/e1/cancel", ""), "id", "e1")
	h.CancelExecution(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !svc.cancelled {
		t.Fatal("expected cancel to be invoked")
	}
}

func TestRetryExecution_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowExecSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/executions/e1/retry", ""), "id", "e1")
	h.RetryExecution(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !svc.retried {
		t.Fatal("expected retry to be invoked")
	}
}

func TestCancelExecution_HTTP_ForbiddenForCashier(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(cashierWorkflowHTTPRequest(http.MethodPost, "/executions/e1/cancel", ""), "id", "e1")
	h.CancelExecution(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d", rec.Code)
	}
}

// The retry body is optional and chooses where the retry begins.
func TestRetryExecution_HTTP_PassesWhereToStart(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		from       string
	}{
		{"no body", "", http.StatusAccepted, ""},
		{"empty object", "{}", http.StatusAccepted, ""},
		{"from the failed step", `{"from":"failed"}`, http.StatusAccepted, wftypes.RetryFromFailed},
		{"from the start", `{"from":"start"}`, http.StatusAccepted, wftypes.RetryFromStart},
		{"not JSON", "{", http.StatusBadRequest, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockWorkflowExecSvc{}
			h := newWorkflowHTTPTest(t, svc)
			rec := httptest.NewRecorder()
			req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/executions/e1/retry", tc.body), "id", "e1")
			h.RetryExecution(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			if svc.retried != (tc.status == http.StatusAccepted) || svc.retryRequest.From != tc.from {
				t.Fatalf("retried=%v from=%q, want from=%q", svc.retried, svc.retryRequest.From, tc.from)
			}
		})
	}
}
