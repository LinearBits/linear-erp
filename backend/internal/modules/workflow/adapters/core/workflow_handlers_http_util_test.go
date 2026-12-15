package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func newWorkflowHTTPTest(t *testing.T, svc Service) *HTTP {
	t.Helper()
	return &HTTP{deps: HTTPDeps{
		CheckPluginEnabled: func(context.Context) error { return nil },
		Svc:                svc,
		VerifyTenant:       func(*http.Request) error { return nil },
		RespondErr:         platformhttp.RespondError,
		DecodeJSON:         platformhttp.DecodeJSON,
		Guard: func(r *http.Request, action string) error {
			return authztest.RealAuthorizationPort().CheckPermission(r.Context(), workflowResource, action)
		},
		AuthView: func(r *http.Request) error {
			return authztest.RealAuthorizationPort().CheckPermission(r.Context(), workflowResource, "view")
		},
		AuthEdit: func(r *http.Request) error {
			return authztest.RealAuthorizationPort().CheckPermission(r.Context(), workflowResource, "edit")
		},
	}}
}

func adminWorkflowHTTPRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u1",
		Role:     "admin",
	}))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func withChiURLParam(req *http.Request, key, val string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, val)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}

func cashierWorkflowHTTPRequest(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{
		TenantID: "t1",
		UserID:   "u2",
		Role:     "cashier",
	}))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}
