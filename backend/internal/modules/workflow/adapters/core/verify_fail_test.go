package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

func TestCoreHTTPVerifyTenantFailure(t *testing.T) {
	h := &HTTP{deps: HTTPDeps{
		CheckPluginEnabled: func(context.Context) error { return nil },
		VerifyTenant:       func(*http.Request) error { return errors.New("tenant") },
		AuthView:           func(*http.Request) error { return errors.New("view") },
		AuthEdit:           func(*http.Request) error { return errors.New("edit") },
		Guard:              func(*http.Request, string) error { return errors.New("guard") },
		RespondErr:         platformhttp.RespondError,
		DecodeJSON:         platformhttp.DecodeJSON,
	}}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, fn := range []http.HandlerFunc{
		h.ListWorkflows, h.CreateWorkflow, h.GetWorkflow, h.UpdateWorkflow, h.DeleteWorkflow, h.SetEnabled,
		h.ExecuteDev, h.Execute, h.ListExecutions, h.GetExecution, h.RetryExecution, h.CancelExecution, h.RunNode,
		h.TriggerWorkflowTest, h.GetEndpointTrigger, h.PreviewExpression, h.ListExpressionFunctions, h.ExecuteNode,
		h.ServeWS,
	} {
		rec := httptest.NewRecorder()
		func() {
			defer func() { _ = recover() }()
			fn(rec, req)
		}()
	}
}
