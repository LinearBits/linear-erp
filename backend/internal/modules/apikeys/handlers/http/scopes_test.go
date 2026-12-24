package apikeyshttp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type scopeTestAuth struct {
	plugincaps.AuthorizationPort
	allowed      map[string]bool
	beyondReason string
}

type scopeTestAreaAuth struct {
	scopeTestAuth
}

func (a scopeTestAreaAuth) AreaBeyondCreator(_ context.Context, _ [][2]string) string {
	return a.beyondReason
}

func (a scopeTestAuth) CheckPermission(_ context.Context, resource, action string) error {
	if a.allowed[resource+":"+action] {
		return nil
	}
	return apperr.Forbidden("missing " + resource + ":" + action)
}

func (a scopeTestAuth) CheckPermissionWithLimits(_ context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	if a.allowed[resource+":"+action] {
		return plugincaps.RoleLimits{}, nil
	}
	return plugincaps.RoleLimits{}, apperr.Forbidden("missing " + resource + ":" + action)
}

func TestHandleListScopesPositiveAndNegative(t *testing.T) {
	t.Parallel()

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t-1", CompanyID: "c-1", UserID: "u-1", Role: "company_admin",
	})

	t.Run("positive view-only caller can grant read:sales but not write:sales", func(t *testing.T) {
		routes := NewRoutes(nil, scopeTestAuth{allowed: map[string]bool{
			"apikey:create": true,
			"sale:view":     true,
		}}).WithRequestsPerMinute(120)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/companies/c-1/api-keys/scopes", nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		routes.HandleListScopes(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var env struct {
			Data struct {
				Sets            []scopeSet  `json:"sets"`
				Areas           []scopeArea `json:"areas"`
				RequestsAMinute int         `json:"requests_a_minute"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
		body := env.Data
		if body.RequestsAMinute != 120 {
			t.Fatalf("expected requests_a_minute=120, got %d", body.RequestsAMinute)
		}
		if len(body.Areas) == 0 {
			t.Fatalf("expected non-empty areas list")
		}
		byScope := map[string]string{}
		for _, s := range body.Sets {
			byScope[s.Scope] = s.Refused
		}
		if byScope["read:sales"] != "" {
			t.Fatalf("expected read:sales allowed, got refused=%q", byScope["read:sales"])
		}
		if byScope["write:sales"] != "you do not hold sale:edit" {
			t.Fatalf("expected write:sales refused, got %q", byScope["write:sales"])
		}
	})

	t.Run("negative caller without apikey:create is refused with 403", func(t *testing.T) {
		routes := NewRoutes(nil, scopeTestAuth{allowed: map[string]bool{"sale:view": true}})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/companies/c-1/api-keys/scopes", nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		routes.HandleListScopes(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestHandleCreateAPIKeyTenantAndScopeIsolation(t *testing.T) {
	t.Parallel()

	routes := NewRoutes(nil, scopeTestAuth{allowed: map[string]bool{
		"apikey:create": true,
		"sale:view":     true,
	}})

	makeReq := func(scope tenant.Scope, companyID string, payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/companies/"+companyID+"/api-keys", bytes.NewBufferString(payload))
		req.Header.Set("Content-Type", "application/json")
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("companyId", companyID)
		req = req.WithContext(context.WithValue(tenant.WithScope(req.Context(), scope), chi.RouteCtxKey, rctx))
		rec := httptest.NewRecorder()
		routes.HandleCreateAPIKey(rec, req)
		return rec
	}

	t.Run("negative cross-company request returns 403", func(t *testing.T) {
		rec := makeReq(tenant.Scope{TenantID: "t-1", CompanyID: "c-1", Role: "company_admin"}, "c-2", `{"name":"k","scopes":["read:sales"]}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("negative missing tenant scope returns 400", func(t *testing.T) {
		rec := makeReq(tenant.Scope{CompanyID: "c-1", Role: "company_admin"}, "c-1", `{"name":"k","scopes":["read:sales"]}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("negative unheld scope returns 403", func(t *testing.T) {
		rec := makeReq(tenant.Scope{TenantID: "t-1", CompanyID: "c-1", Role: "company_admin"}, "c-1", `{"name":"k","scopes":["write:sales"]}`)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("negative whole-area scope fails closed without AreaBeyondCreator", func(t *testing.T) {
		wholeRoutes := NewRoutes(nil, scopeTestAuth{allowed: map[string]bool{
			"apikey:create": true,
			"vendor:view":   true,
		}})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/companies/c-1/api-keys", bytes.NewBufferString(`{"name":"k","scopes":["read:vendor"]}`))
		req.Header.Set("Content-Type", "application/json")
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("companyId", "c-1")
		req = req.WithContext(context.WithValue(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", Role: "company_admin"}), chi.RouteCtxKey, rctx))
		rec := httptest.NewRecorder()
		wholeRoutes.HandleCreateAPIKey(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("negative whole-area scope denied when beyond creator", func(t *testing.T) {
		wholeRoutes := NewRoutes(nil, scopeTestAreaAuth{scopeTestAuth{
			allowed:      map[string]bool{"apikey:create": true, "vendor:view": true},
			beyondReason: "your role covers only some of these records",
		}})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/companies/c-1/api-keys", bytes.NewBufferString(`{"name":"k","scopes":["read:vendor"]}`))
		req.Header.Set("Content-Type", "application/json")
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("companyId", "c-1")
		req = req.WithContext(context.WithValue(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t-1", CompanyID: "c-1", Role: "company_admin"}), chi.RouteCtxKey, rctx))
		rec := httptest.NewRecorder()
		wholeRoutes.HandleCreateAPIKey(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
