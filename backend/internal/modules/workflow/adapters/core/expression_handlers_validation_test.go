package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type stubWorkflowCoreSvc struct{}

func (stubWorkflowCoreSvc) CountWorkflows(context.Context) (int, error) { return 0, nil }
func (stubWorkflowCoreSvc) ListWorkflows(context.Context, int, int) ([]wftypes.Workflow, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) GetWorkflow(context.Context, string) (*wftypes.Workflow, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) CreateWorkflow(context.Context, wftypes.CreateWorkflowRequest) (*wftypes.Workflow, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) UpdateWorkflow(context.Context, string, wftypes.UpdateWorkflowRequest) (*wftypes.Workflow, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) DeleteWorkflow(context.Context, string) error { return nil }
func (stubWorkflowCoreSvc) SetEnabled(context.Context, string, bool, *time.Time) (time.Time, error) {
	return time.Time{}, nil
}
func (stubWorkflowCoreSvc) ExecuteTestAsync(context.Context, string, map[string]any) (*wftypes.WorkflowExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) ExecuteAsync(context.Context, string, map[string]any) (*wftypes.WorkflowExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) ExecuteTrigger(context.Context, string, nodes.Env) (*wftypes.WorkflowExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) ExecuteTriggerAsync(context.Context, string, nodes.Env) (*wftypes.WorkflowExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) EnvForContext(context.Context) nodes.Env { return nodes.Env{} }
func (stubWorkflowCoreSvc) WebhookSecret(context.Context, string) (string, error) {
	return "", ErrTriggerSecretMissing
}
func (stubWorkflowCoreSvc) RotateWebhookSecret(context.Context, string) (string, error) {
	return "", nil
}
func (stubWorkflowCoreSvc) ResolveWorkflowCompanyID(context.Context, string) (string, error) {
	return "", nil
}
func (stubWorkflowCoreSvc) ListExecutions(context.Context, wftypes.ExecutionListFilter) (wftypes.ExecutionPage, error) {
	return wftypes.ExecutionPage{}, nil
}
func (stubWorkflowCoreSvc) GetExecution(context.Context, string) (*wftypes.WorkflowExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) CancelExecution(context.Context, string) (bool, error) { return false, nil }
func (stubWorkflowCoreSvc) PreviewSchedule(context.Context, wftypes.SchedulePreviewRequest) (*wftypes.SchedulePreview, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) GetWorkflowSchedule(context.Context, string) (*wftypes.WorkflowSchedule, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) RetryExecution(context.Context, string, wftypes.RetryExecutionRequest) (*wftypes.WorkflowExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) PreviewExpression(_ context.Context, _ wftypes.ExpressionPreviewRequest) (*wftypes.ExpressionPreviewResponse, error) {
	return &wftypes.ExpressionPreviewResponse{Result: "ok"}, nil
}
func (stubWorkflowCoreSvc) ExecuteNode(_ context.Context, _ wftypes.ExecuteNodeRequest) (*wftypes.NodeExecution, error) {
	return &wftypes.NodeExecution{}, nil
}
func (stubWorkflowCoreSvc) RunNode(context.Context, string, wftypes.RunNodeRequest) (*wftypes.NodeExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) ExecuteNodeByType(context.Context, string, map[string]any) (*wftypes.NodeExecution, error) {
	return nil, nil
}
func (stubWorkflowCoreSvc) GetEndpointTrigger(context.Context, string) (*WorkflowTriggerRow, error) {
	return nil, nil
}

func newExpressionTestHTTP(t *testing.T) *HTTP {
	t.Helper()
	return &HTTP{deps: HTTPDeps{
		CheckPluginEnabled: func(context.Context) error { return nil },
		Svc:                stubWorkflowCoreSvc{},
		VerifyTenant: func(*http.Request) error {
			return nil
		},
		Guard: func(r *http.Request, action string) error {
			return authztest.RealAuthorizationPort().CheckPermission(r.Context(), workflowResource, action)
		},
		RespondErr: platformhttp.RespondError,
		DecodeJSON: platformhttp.DecodeJSON,
	}}
}

func adminWorkflowRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "admin",
	}))
	return req
}

func TestPreviewExpression_ValidationErrors(t *testing.T) {
	h := newExpressionTestHTTP(t)

	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"missing expression", `{}`, http.StatusBadRequest},
		{"empty expression", `{"expression":""}`, http.StatusBadRequest},
		{"expression too long", `{"expression":"` + strings.Repeat("a", 8193) + `"}`, http.StatusBadRequest},
		{"invalid json", `{`, http.StatusBadRequest},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.PreviewExpression(rec, adminWorkflowRequest(http.MethodPost, "/", tc.body))
			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPreviewExpression_Success(t *testing.T) {
	h := newExpressionTestHTTP(t)
	rec := httptest.NewRecorder()
	h.PreviewExpression(rec, adminWorkflowRequest(http.MethodPost, "/", `{"expression":"1 + 1"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestListExpressionFunctions_Success(t *testing.T) {
	h := newExpressionTestHTTP(t)
	rec := httptest.NewRecorder()
	h.ListExpressionFunctions(rec, adminWorkflowRequest(http.MethodGet, "/", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"dateAdd"`) {
		t.Fatalf("expected dateAdd in catalog: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"workflow"`) {
		t.Fatalf("expected workflow variable: %s", rec.Body.String())
	}
}

func TestExecuteNode_ValidationErrors(t *testing.T) {
	h := newExpressionTestHTTP(t)

	tests := []struct {
		name string
		body string
	}{
		{"missing node id", `{"node":{"type":"math"}}`},
		{"missing node type", `{"node":{"id":"n1"}}`},
		{"invalid json", `{`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ExecuteNode(rec, adminWorkflowRequest(http.MethodPost, "/", tc.body))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestPreviewExpression_RequiresPermission(t *testing.T) {
	h := newExpressionTestHTTP(t)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"expression":"1"}`))
	rec := httptest.NewRecorder()
	h.PreviewExpression(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d, want 401", rec.Code)
	}
}

func TestExecuteNode_RequiresManagePermission(t *testing.T) {
	h := newExpressionTestHTTP(t)
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"node":{"id":"n1","type":"math"}}`))
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", Role: "viewer"}))
	rec := httptest.NewRecorder()
	h.ExecuteNode(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("viewer should not execute nodes, status=%d", rec.Code)
	}
}
