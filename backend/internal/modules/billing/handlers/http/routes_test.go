package billinghttp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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

func TestProtectedRouteRequiresAuth(t *testing.T) {
	h := NewRoutes(nil, "", testAuthPort{})
	req := httptest.NewRequest(http.MethodGet, "/billing/subscription", nil)
	rec := httptest.NewRecorder()
	h.HandleGetSubscription(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

// The app is served from the workspace host and calls the API on another one:
// a return URL on the page's own site must pass, and only that site.
func TestRequireSameOriginURL_UsesTheAppOriginNotTheAPIHost(t *testing.T) {
	fromApp := httptest.NewRequest(http.MethodPost, "https://api.example.com/api/v1/billing/checkout", nil)
	fromApp.Header.Set("Origin", "https://acme.example.com")
	if err := requireSameOriginURL("https://acme.example.com/settings/billing", fromApp); err != nil {
		t.Fatalf("a URL on the app's own site was refused: %v", err)
	}
	for _, elsewhere := range []string{
		"https://evil.example.org/x",
		"https://api.example.com/x",
		"http://acme.example.com/settings/billing",
		"https://evil.example.org@acme.example.com/settings/billing",
		"/settings/billing",
	} {
		if err := requireSameOriginURL(elsewhere, fromApp); err == nil {
			t.Fatalf("%q was accepted for a request from https://acme.example.com", elsewhere)
		}
	}

	noOrigin := httptest.NewRequest(http.MethodPost, "https://api.example.com/api/v1/billing/checkout", nil)
	if err := requireSameOriginURL("https://api.example.com/done", noOrigin); err != nil {
		t.Fatalf("without an Origin the API's own host applies: %v", err)
	}
	if err := requireSameOriginURL("https://acme.example.com/done", noOrigin); err == nil {
		t.Fatal("without an Origin another host was accepted")
	}
}

// The subscription pays for the whole workspace: the admin of one company
// holds billing:edit through the wildcard but may not start, cancel or change it.
func TestSubscriptionChangesNeedTheWorkspaceOwner(t *testing.T) {
	h := NewRoutes(nil, "", testAuthPort{})
	for _, tc := range []struct {
		name   string
		handle http.HandlerFunc
		body   string
	}{
		{"checkout", h.HandleCheckout, `{"plan_code":"pro","cycle":"monthly","success_url":"https://acme.example.com/ok","cancel_url":"https://acme.example.com/no"}`},
		{"portal", h.HandlePortal, `{"return_url":"https://acme.example.com/billing"}`},
	} {
		req := httptest.NewRequest(http.MethodPost, "https://acme.example.com/api/v1/billing/"+tc.name, strings.NewReader(tc.body))
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "tenant-1", CompanyID: "company-1", Role: "company_admin"}))
		rec := httptest.NewRecorder()
		tc.handle(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s by a company admin: got %d (body: %s), want 403", tc.name, rec.Code, rec.Body.String())
		}
	}
}
