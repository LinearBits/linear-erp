package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

type mockWorkflowExecuteSvc struct {
	stubWorkflowCoreSvc
	testParams  map[string]any
	asyncParams map[string]any
	asyncCalled bool
	asyncErr    error
	exec        *wftypes.WorkflowExecution
}

func (m *mockWorkflowExecuteSvc) ExecuteTestAsync(_ context.Context, _ string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	m.testParams = params
	if m.exec != nil {
		return m.exec, nil
	}
	return &wftypes.WorkflowExecution{ID: "exec-test", Status: wftypes.StatusSubmitted, Mode: wftypes.ExecutionModeTest}, nil
}

func (m *mockWorkflowExecuteSvc) ExecuteAsync(_ context.Context, _ string, params map[string]any) (*wftypes.WorkflowExecution, error) {
	m.asyncCalled = true
	m.asyncParams = params
	if m.asyncErr != nil {
		return nil, m.asyncErr
	}
	if m.exec != nil {
		return m.exec, nil
	}
	return &wftypes.WorkflowExecution{ID: "exec-async", Status: wftypes.StatusSubmitted}, nil
}

func (m *mockWorkflowExecuteSvc) GetExecution(_ context.Context, _ string) (*wftypes.WorkflowExecution, error) {
	if m.exec != nil {
		return m.exec, nil
	}
	return &wftypes.WorkflowExecution{ID: "e1", Status: "running"}, nil
}

// execute/dev is the studio's Run button: a test run that answers at once with
// the execution to follow, and never a production run.
func TestExecuteDev_HTTP_StartsATestRunAndReturnsTheExecution(t *testing.T) {
	svc := &mockWorkflowExecuteSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/execute/dev", `{"entityType":"Order","entityId":"o1"}`), "id", "wf-1")
	h.ExecuteDev(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if svc.testParams["entity_type"] != "Order" || svc.asyncCalled {
		t.Fatalf("testParams=%#v asyncCalled=%v, want a test run and no production run", svc.testParams, svc.asyncCalled)
	}
	var wrapper struct {
		Data wftypes.WorkflowExecution `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapper); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if wrapper.Data.ID != "exec-test" || wrapper.Data.Mode != wftypes.ExecutionModeTest {
		t.Fatalf("response = %+v, want the submitted test execution", wrapper.Data)
	}
}

func TestExecuteDev_HTTP_ForbiddenForCashier(t *testing.T) {
	svc := &mockWorkflowExecuteSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(cashierWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/execute/dev", `{}`), "id", "wf-1")
	h.ExecuteDev(rec, req)
	if rec.Code != http.StatusForbidden || svc.testParams != nil {
		t.Fatalf("status=%d, a test run needs workflow manage", rec.Code)
	}
}

func TestExecute_HTTP_IdempotencyKeyHeader(t *testing.T) {
	svc := &mockWorkflowExecuteSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/execute", ""), "id", "wf-1")
	req.Header.Set("Idempotency-Key", " order-42 ")
	h.Execute(rec, req)
	if rec.Code != http.StatusAccepted || svc.asyncParams["_idempotency_key"] != "manual:wf-1:order-42" {
		t.Fatalf("status=%d params=%#v, want the header passed as the workflow's idempotency key", rec.Code, svc.asyncParams)
	}

	// A key that is already taken is a typed conflict, not a 500.
	svc = &mockWorkflowExecuteSvc{asyncErr: apperr.Conflict("an execution with this idempotency key already exists").
		WithDetails(map[string]any{"executionId": "exec-1"})}
	h = newWorkflowHTTPTest(t, svc)
	rec = httptest.NewRecorder()
	req = withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/execute", ""), "id", "wf-1")
	req.Header.Set("Idempotency-Key", "order-42")
	h.Execute(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "exec-1") {
		t.Fatalf("status=%d body=%s, want 409 naming the execution that holds the key", rec.Code, rec.Body.String())
	}
}

func TestExecute_HTTP_Accepted(t *testing.T) {
	svc := &mockWorkflowExecuteSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/execute", `{}`), "id", "wf-1")
	h.Execute(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !svc.asyncCalled {
		t.Fatal("expected ExecuteAsync to be called")
	}
}

func TestExecuteDev_HTTP_InvalidBody(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPost, "/workflows/wf-1/execute/dev", `{`), "id", "wf-1")
	h.ExecuteDev(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestGetExecution_HTTP_DecodesWrappedResponse(t *testing.T) {
	svc := &mockWorkflowExecuteSvc{exec: &wftypes.WorkflowExecution{ID: "e1", Status: "running"}}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/executions/e1", ""), "id", "e1")
	h.GetExecution(rec, req)
	var wrapper struct {
		Data wftypes.WorkflowExecution `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapper); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if wrapper.Data.ID != "e1" {
		t.Fatalf("got %+v", wrapper.Data)
	}
}

type mockScheduleSvc struct {
	stubWorkflowCoreSvc
	previewReq wftypes.SchedulePreviewRequest
	previewErr error
	schedule   *wftypes.WorkflowSchedule
}

func (m *mockScheduleSvc) PreviewSchedule(_ context.Context, req wftypes.SchedulePreviewRequest) (*wftypes.SchedulePreview, error) {
	m.previewReq = req
	if m.previewErr != nil {
		return nil, m.previewErr
	}
	return &wftypes.SchedulePreview{ScheduleExpression: req.ScheduleExpression, Timezone: "Asia/Riyadh"}, nil
}

func (m *mockScheduleSvc) GetWorkflowSchedule(_ context.Context, workflowID string) (*wftypes.WorkflowSchedule, error) {
	m.schedule.WorkflowID = workflowID
	return m.schedule, nil
}

func TestPreviewSchedule_HTTP(t *testing.T) {
	svc := &mockScheduleSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	h.PreviewSchedule(rec, adminWorkflowHTTPRequest(http.MethodPost, "/workflows/schedule/preview",
		`{"scheduleExpression":"0 9 * * MON-FRI","timezone":"Asia/Riyadh","count":3}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	want := wftypes.SchedulePreviewRequest{ScheduleExpression: "0 9 * * MON-FRI", Timezone: "Asia/Riyadh", Count: 3}
	if svc.previewReq != want {
		t.Fatalf("request = %+v, want %+v", svc.previewReq, want)
	}

	svc = &mockScheduleSvc{previewErr: apperr.Validation(`invalid schedule "61 * * * *": minute: 61 is outside 0-59`)}
	h = newWorkflowHTTPTest(t, svc)
	rec = httptest.NewRecorder()
	h.PreviewSchedule(rec, adminWorkflowHTTPRequest(http.MethodPost, "/workflows/schedule/preview", `{"scheduleExpression":"61 * * * *"}`))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "minute") {
		t.Fatalf("status=%d body=%s, want 422 naming the field", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.PreviewSchedule(rec, adminWorkflowHTTPRequest(http.MethodPost, "/workflows/schedule/preview", `{`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed body: status=%d, want 400", rec.Code)
	}
}

func TestGetWorkflowSchedule_HTTP(t *testing.T) {
	svc := &mockScheduleSvc{schedule: &wftypes.WorkflowSchedule{ScheduleExpression: "0 9 * * *", Timezone: "Asia/Riyadh", Active: true}}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/workflows/wf-1/schedule", ""), "id", "wf-1")
	h.GetWorkflowSchedule(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"workflowId":"wf-1"`) || !strings.Contains(rec.Body.String(), `"timezone":"Asia/Riyadh"`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
