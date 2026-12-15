package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

type mockWorkflowCRUDSvc struct {
	stubWorkflowCoreSvc
	count     int
	workflows []wftypes.Workflow
	wf        *wftypes.Workflow
	created   *wftypes.CreateWorkflowRequest
	updated   *wftypes.UpdateWorkflowRequest
	deletedID string
	enabled   *bool
	version   *time.Time
}

func (m *mockWorkflowCRUDSvc) CountWorkflows(context.Context) (int, error) {
	return m.count, nil
}

func (m *mockWorkflowCRUDSvc) ListWorkflows(_ context.Context, _, _ int) ([]wftypes.Workflow, error) {
	return m.workflows, nil
}

func (m *mockWorkflowCRUDSvc) GetWorkflow(_ context.Context, _ string) (*wftypes.Workflow, error) {
	return m.wf, nil
}

func (m *mockWorkflowCRUDSvc) CreateWorkflow(_ context.Context, req wftypes.CreateWorkflowRequest) (*wftypes.Workflow, error) {
	m.created = &req
	if m.wf != nil {
		return m.wf, nil
	}
	return &wftypes.Workflow{ID: "wf-new", Name: req.Name}, nil
}

func (m *mockWorkflowCRUDSvc) UpdateWorkflow(_ context.Context, _ string, req wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error) {
	m.updated = &req
	if m.wf != nil {
		return m.wf, nil
	}
	return &wftypes.Workflow{ID: "wf-1", Name: req.Name}, nil
}

func (m *mockWorkflowCRUDSvc) DeleteWorkflow(_ context.Context, id string) error {
	m.deletedID = id
	return nil
}

func (m *mockWorkflowCRUDSvc) SetEnabled(_ context.Context, _ string, enabled bool, version *time.Time) (time.Time, error) {
	m.enabled = &enabled
	m.version = version
	return time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC), nil
}

func TestListWorkflows_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{
		count:     2,
		workflows: []wftypes.Workflow{{ID: "wf-1", Name: "A"}, {ID: "wf-2", Name: "B"}},
	}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	h.ListWorkflows(rec, adminWorkflowHTTPRequest(http.MethodGet, "/workflows?page=1&size=10", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var wrapper struct {
		Data wftypes.ListWorkflowsResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapper); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if wrapper.Data.Meta.Total != 2 || len(wrapper.Data.Workflows) != 2 {
		t.Fatalf("unexpected response: %+v", wrapper.Data)
	}
}

func TestListWorkflows_HTTP_ForbiddenWithoutPermission(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	h.ListWorkflows(rec, cashierWorkflowHTTPRequest(http.MethodGet, "/workflows", ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestCreateWorkflow_HTTP_ValidationAndSuccess(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{}
	h := newWorkflowHTTPTest(t, svc)

	rec := httptest.NewRecorder()
	h.CreateWorkflow(rec, adminWorkflowHTTPRequest(http.MethodPost, "/workflows", `{}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty name: status=%d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.CreateWorkflow(rec, adminWorkflowHTTPRequest(http.MethodPost, "/workflows", `{"name":"Order flow"}`))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if svc.created == nil || svc.created.Name != "Order flow" {
		t.Fatalf("CreateWorkflow not called: %+v", svc.created)
	}
}

func TestGetWorkflow_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{wf: &wftypes.Workflow{ID: "wf-1", Name: "Demo"}}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodGet, "/workflows/wf-1", ""), "id", "wf-1")
	h.GetWorkflow(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateWorkflow_HTTP_RequiresName(t *testing.T) {
	h := newWorkflowHTTPTest(t, stubWorkflowCoreSvc{})
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPut, "/workflows/wf-1", `{}`), "id", "wf-1")
	h.UpdateWorkflow(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestUpdateWorkflow_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPut, "/workflows/wf-1", `{"name":"Renamed","description":"","version":"2026-10-04T00:00:00.123456Z"}`), "id", "wf-1")
	h.UpdateWorkflow(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if svc.updated == nil || svc.updated.Name != "Renamed" {
		t.Fatalf("unexpected update: %+v", svc.updated)
	}
	if want := time.Date(2026, 10, 4, 0, 0, 0, 123456000, time.UTC); svc.updated.Version == nil || !svc.updated.Version.Equal(want) {
		t.Fatalf("version = %v, want %v to the microsecond", svc.updated.Version, want)
	}
	if svc.updated.Description == nil || *svc.updated.Description != "" {
		t.Fatalf("description was not decoded as an empty value: %+v", svc.updated.Description)
	}
}

func TestDeleteWorkflow_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodDelete, "/workflows/wf-9", ""), "id", "wf-9")
	h.DeleteWorkflow(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d", rec.Code)
	}
	if svc.deletedID != "wf-9" {
		t.Fatalf("deletedID=%q", svc.deletedID)
	}
}

func TestSetEnabled_HTTP_Success(t *testing.T) {
	svc := &mockWorkflowCRUDSvc{}
	h := newWorkflowHTTPTest(t, svc)
	rec := httptest.NewRecorder()
	req := withChiURLParam(adminWorkflowHTTPRequest(http.MethodPatch, "/workflows/wf-1/enabled", `{"enabled":true,"version":"2026-10-04T00:00:00Z"}`), "id", "wf-1")
	h.SetEnabled(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if svc.enabled == nil || !*svc.enabled {
		t.Fatalf("enabled=%v", svc.enabled)
	}
	if svc.version == nil || !svc.version.Equal(time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("version=%v", svc.version)
	}
	var response struct {
		Data struct {
			Enabled   bool      `json:"enabled"`
			UpdatedAt time.Time `json:"updatedAt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.Data.Enabled || response.Data.UpdatedAt.IsZero() {
		t.Fatalf("response=%+v", response)
	}
}
