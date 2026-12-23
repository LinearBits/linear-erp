package apikeys

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	apikeyshttp "github.com/LinearBits/linear-erp/internal/modules/apikeys/handlers/http"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/service"
	"github.com/LinearBits/linear-erp/internal/modules/apikeys/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// testAuthPort gates on tenant role presence so unauthenticated requests fail
// closed without importing platform/auth (depguard ratchet).
type testAuthPort struct{}

func (testAuthPort) Authorize(ctx context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if err := (testAuthPort{}).CheckPermission(ctx, req.Resource, req.Action); err != nil {
		return plugincaps.AuthorizeResult{Allowed: false, Reason: err.Error()}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (testAuthPort) CheckPermission(ctx context.Context, _, _ string) error {
	if tenant.FromContext(ctx).Role == "" {
		return apperr.Unauthorized("unauthenticated: no role in context")
	}
	return nil
}

func (testAuthPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	if err := (testAuthPort{}).CheckPermission(ctx, resource, action); err != nil {
		return plugincaps.RoleLimits{}, err
	}
	return plugincaps.RoleLimits{}, nil
}

func (testAuthPort) GetPermissions(context.Context, string, string) ([]string, error) {
	return nil, nil
}

func (testAuthPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return true
}

func (testAuthPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (testAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (testAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

type mockAPIKeyRepository struct {
	deleteErr     error
	updateHashErr error
	scopes        []string
	rolled        bool
	page          types.ListFilter
}

func (m *mockAPIKeyRepository) Scopes(context.Context, string, string) ([]string, error) {
	return m.scopes, nil
}

func (m *mockAPIKeyRepository) Lock(_ context.Context, id, companyID string) (*types.APIKey, error) {
	return &types.APIKey{ID: id, CompanyID: companyID}, nil
}

func (m *mockAPIKeyRepository) WithAudit(ctx context.Context, change func(context.Context) (*audit.Entry, error)) error {
	_, err := change(ctx)
	return err
}

func (m *mockAPIKeyRepository) Insert(ctx context.Context, key *types.APIKey) error {
	return nil
}
func (m *mockAPIKeyRepository) ListPage(_ context.Context, companyID string, filter types.ListFilter) (types.ListPage, error) {
	m.page = filter
	return types.ListPage{Items: []types.APIKey{{ID: "key-1", CompanyID: companyID}}, HasMore: true}, nil
}

func (m *mockAPIKeyRepository) ListByCompany(ctx context.Context, companyID string) ([]types.APIKey, error) {
	return []types.APIKey{}, nil
}
func (m *mockAPIKeyRepository) Delete(ctx context.Context, id, companyID string) error {
	return m.deleteErr
}
func (m *mockAPIKeyRepository) UpdateHash(ctx context.Context, id, companyID, keyHash, keyPrefix, rolledBy string) error {
	m.rolled = m.updateHashErr == nil
	return m.updateHashErr
}
func (m *mockAPIKeyRepository) Verify(ctx context.Context, rawKey string) (*types.APIKey, error) {
	return nil, nil
}

func (m *mockAPIKeyRepository) CompanyInTenant(context.Context, string, string) (bool, error) {
	return true, nil
}

func setupTestHandler() (*chi.Mux, *apikeyshttp.Routes) {
	repo := &mockAPIKeyRepository{}
	h := apikeyshttp.NewRoutes(service.NewService(repo), testAuthPort{})
	r := chi.NewRouter()
	r.Post("/companies/{companyId}/api-keys", h.HandleCreateAPIKey)
	r.Get("/companies/{companyId}/api-keys", h.HandleListAPIKeys)
	r.Delete("/companies/{companyId}/api-keys/{keyId}", h.HandleDeleteAPIKey)
	r.Post("/companies/{companyId}/api-keys/{keyId}/roll", h.HandleRollAPIKey)
	return r, h
}

func TestHandleCreateAPIKey(t *testing.T) {
	router, _ := setupTestHandler()
	body, _ := json.Marshal(map[string]any{
		"name":   "test-key",
		"scopes": []string{"read:inventory"},
	})
	req := httptest.NewRequest("POST", "/companies/company-test/api-keys", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(testutil.AdminContext(t))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", rec.Code)
	}
}

func TestHandleListAPIKeys(t *testing.T) {
	router, _ := setupTestHandler()
	req := httptest.NewRequest("GET", "/companies/company-test/api-keys", nil)
	req = req.WithContext(testutil.AdminContext(t))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
}

type noAPIKeyViewAuth struct{ testAuthPort }

func (a noAPIKeyViewAuth) CheckPermission(ctx context.Context, resource, action string) error {
	if resource == "apikey" && action == plugincaps.ActionView {
		return apperr.Forbidden("API key view denied")
	}
	return a.testAuthPort.CheckPermission(ctx, resource, action)
}

func TestHandleListAPIKeysPage(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		status    string
		auth      plugincaps.AuthorizationPort
		companyID string
		want      int
	}{
		{name: "permitted", status: "expired", auth: testAuthPort{}, companyID: "company-test", want: http.StatusOK},
		{name: "permission denied", status: "expired", auth: noAPIKeyViewAuth{}, companyID: "company-test", want: http.StatusForbidden},
		{name: "outside active company", status: "expired", auth: testAuthPort{}, companyID: "different-company", want: http.StatusForbidden},
		{name: "invalid status", status: "invalid", auth: testAuthPort{}, companyID: "company-test", want: http.StatusBadRequest},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			repo := &mockAPIKeyRepository{}
			handler := apikeyshttp.NewRoutes(service.NewService(repo), scenario.auth)
			r := chi.NewRouter()
			r.Get("/companies/{companyId}/api-keys", handler.HandleListAPIKeys)
			req := httptest.NewRequest("GET", "/companies/"+scenario.companyID+"/api-keys?view=page&page=3&size=25&q=+Old+Key+&status="+scenario.status, nil)
			scope := tenant.FromContext(testutil.AdminContext(t))
			scope.CompanyID = "company-test"
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req.WithContext(tenant.WithScope(req.Context(), scope)))
			if rec.Code != scenario.want {
				t.Fatalf("status = %d, want %d", rec.Code, scenario.want)
			}
			if scenario.want != http.StatusOK {
				if repo.page.Size != 0 {
					t.Fatal("an invalid request reached the repository")
				}
				return
			}
			want := types.ListFilter{Query: "Old Key", Status: "expired", Size: 25, Offset: 50}
			if repo.page != want {
				t.Fatalf("page filter = %+v, want %+v", repo.page, want)
			}
			var response struct {
				Data types.ListPage `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || !response.Data.HasMore || len(response.Data.Items) != 1 {
				t.Fatalf("invalid page response: %s (%v)", rec.Body.String(), err)
			}
		})
	}
}

func TestHandleDeleteAPIKeyPreservesNotFound(t *testing.T) {
	repo := &mockAPIKeyRepository{deleteErr: apperr.NotFound("api key", "missing")}
	h := apikeyshttp.NewRoutes(service.NewService(repo), testAuthPort{})
	router := chi.NewRouter()
	router.Delete("/companies/{companyId}/api-keys/{keyId}", h.HandleDeleteAPIKey)

	req := httptest.NewRequest(http.MethodDelete, "/companies/company-test/api-keys/missing", nil)
	req = req.WithContext(testutil.AdminContext(t))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandleRollAPIKeyPreservesNotFound(t *testing.T) {
	repo := &mockAPIKeyRepository{updateHashErr: apperr.NotFound("api key", "missing")}
	h := apikeyshttp.NewRoutes(service.NewService(repo), testAuthPort{})
	router := chi.NewRouter()
	router.Post("/companies/{companyId}/api-keys/{keyId}/roll", h.HandleRollAPIKey)

	req := httptest.NewRequest(http.MethodPost, "/companies/company-test/api-keys/missing/roll", nil)
	req = req.WithContext(testutil.AdminContext(t))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d: %s", rec.Code, rec.Body.String())
	}
}

// noFinanceAuthPort is a caller who may manage API keys but not edit finance.
type noFinanceAuthPort struct{ testAuthPort }

func (noFinanceAuthPort) CheckPermissionWithLimits(ctx context.Context, resource, action string) (plugincaps.RoleLimits, error) {
	if resource == "account" && action == plugincaps.ActionEdit {
		return plugincaps.RoleLimits{}, apperr.Forbidden("insufficient permissions")
	}
	return testAuthPort{}.CheckPermissionWithLimits(ctx, resource, action)
}

// Rolling returns a working key, so it must hold the caller to the key's
// scopes exactly as creating one does.
func TestHandleRollAPIKeyRefusesScopesTheCallerDoesNotHold(t *testing.T) {
	roll := func(repo *mockAPIKeyRepository) *httptest.ResponseRecorder {
		h := apikeyshttp.NewRoutes(service.NewService(repo), noFinanceAuthPort{})
		router := chi.NewRouter()
		router.Post("/companies/{companyId}/api-keys/{keyId}/roll", h.HandleRollAPIKey)
		req := httptest.NewRequest(http.MethodPost, "/companies/company-test/api-keys/key-1/roll", nil)
		req = req.WithContext(testutil.AdminContext(t))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	finance := &mockAPIKeyRepository{scopes: []string{types.ScopeReadInventory, types.ScopeWriteFinance}}
	if rec := roll(finance); rec.Code != http.StatusForbidden {
		t.Fatalf("rolling a write:finance key without account:edit: expected 403, got %d: %s", rec.Code, rec.Body.String())
	}
	if finance.rolled {
		t.Fatal("the key was rotated although the roll was refused")
	}

	inventory := &mockAPIKeyRepository{scopes: []string{types.ScopeReadInventory}}
	if rec := roll(inventory); rec.Code != http.StatusOK || !inventory.rolled {
		t.Fatalf("rolling a key within the caller's authority: got %d: %s", rec.Code, rec.Body.String())
	}
}
