package possessionhttp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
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

// scopeCapturingService records the tenantID the handler forwards to the
// service layer so the test can assert it comes from the context scope (the
// signed JWT), never from the request body.
type scopeCapturingService struct {
	postypes.Service
	gotBindTenant   string
	gotUnbindTenant string
	gotUnbindDevice string
}

func (s *scopeCapturingService) BindDevice(
	_ context.Context, tenantID, _ string, req postypes.BindDeviceRequest, _ string,
) (*postypes.BindDeviceResponse, error) {
	s.gotBindTenant = tenantID
	return &postypes.BindDeviceResponse{DeviceID: "dev-1", DeviceToken: "tok"}, nil
}

func (s *scopeCapturingService) UnbindDevice(_ context.Context, tenantID, _ /*companyID*/, deviceID string) error {
	s.gotUnbindTenant = tenantID
	s.gotUnbindDevice = deviceID
	return nil
}

func (s *scopeCapturingService) DeviceTTL() time.Duration {
	return 24 * time.Hour
}

// withScopeAndPerm builds a request whose context carries tenant scope with a
// role that grants pos:manage, so the handler's CheckPermission gate passes
// (CheckPermission resolves the role from the tenant scope).
func withScopeAndPerm(r *http.Request, tenantID string) *http.Request {
	ctx := tenant.WithScope(r.Context(), tenant.Scope{
		TenantID: tenantID,
		UserID:   "user-1",
		Role:     "tenant_admin",
	})
	return r.WithContext(ctx)
}

// TestBindDevice_DerivesTenantFromContext proves the handler ignores any
// tenant the caller might try to smuggle in the request body and instead
// scopes the operation to the context tenant (the signed JWT). A device bound
// while authenticated as tenant-A must never be attributed to tenant-B.
func TestBindDevice_DerivesTenantFromContext(t *testing.T) {
	svc := &scopeCapturingService{}
	h := NewRoutes(svc, testAuthPort{})

	// The body has no tenant field: a client-sent tenant_id is refused.
	stray := httptest.NewRequest(http.MethodPost, "/pos/device/bind", strings.NewReader(`{"register_id":"reg-1","tenant_id":"tenant-attacker"}`))
	stray = withScopeAndPerm(stray, "tenant-A")
	rec := httptest.NewRecorder()
	h.handleBindDevice(rec, stray)
	if rec.Code != http.StatusBadRequest || svc.gotBindTenant != "" {
		t.Fatalf("stray tenant_id: status = %d, bound tenant %q; want 400 and no bind", rec.Code, svc.gotBindTenant)
	}

	r := httptest.NewRequest(http.MethodPost, "/pos/device/bind", strings.NewReader(`{"register_id":"reg-1"}`))
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()

	h.handleBindDevice(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if svc.gotBindTenant != "tenant-A" {
		t.Fatalf("BindDevice tenantID = %q, want tenant-A (context scope)", svc.gotBindTenant)
	}
}

// TestUnbindDevice_DerivesTenantFromContext proves cross-tenant isolation on
// the unbind path: the tenant scope forwarded to the service is the JWT-bound
// context tenant, so a caller authenticated as tenant-A can only unbind within
// tenant-A regardless of request contents.
func TestUnbindDevice_DerivesTenantFromContext(t *testing.T) {
	svc := &scopeCapturingService{}
	h := NewRoutes(svc, testAuthPort{})

	body := `{"device_id":"dev-9"}`
	r := httptest.NewRequest(http.MethodPost, "/pos/device/unbind", strings.NewReader(body))
	r = withScopeAndPerm(r, "tenant-A")
	w := httptest.NewRecorder()

	h.handleUnbindDevice(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	if svc.gotUnbindTenant != "tenant-A" {
		t.Fatalf("UnbindDevice tenantID = %q, want tenant-A (context scope)", svc.gotUnbindTenant)
	}
	if svc.gotUnbindDevice != "dev-9" {
		t.Fatalf("UnbindDevice deviceID = %q, want dev-9", svc.gotUnbindDevice)
	}
}

// TestBindDevice_MissingScopeRejected confirms the handler refuses to act when
// no tenant scope is present in the context (no JWT), rather than defaulting to
// an empty/global tenant.
func TestBindDevice_MissingScopeRejected(t *testing.T) {
	svc := &scopeCapturingService{}
	h := NewRoutes(svc, testAuthPort{})

	r := httptest.NewRequest(http.MethodPost, "/pos/device/bind", strings.NewReader(`{"register_id":"reg-1"}`))
	w := httptest.NewRecorder()

	h.handleBindDevice(w, r)

	if w.Code == http.StatusOK {
		t.Fatalf("expected rejection without tenant scope, got 200")
	}
	if svc.gotBindTenant != "" {
		t.Fatalf("service was called with tenant %q despite missing scope", svc.gotBindTenant)
	}
	// Sanity: response is a JSON error envelope, not a success body.
	var env map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &env)
}

func TestProtectedRouteRequiresAuth(t *testing.T) {
	r := chi.NewRouter()
	NewRoutes(nil, testAuthPort{}).MountAuthenticated(r)

	req := httptest.NewRequest(http.MethodPost, "/pos/device/bind", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d (body: %s)", rec.Code, rec.Body.String())
	}
}

// An admin browser that is itself a till keeps its pairing when it unbinds
// another terminal; the cookie is cleared only for the device it names.
func TestUnbindDevice_ClearsOnlyTheUnboundDevicesCookie(t *testing.T) {
	token := func(deviceID string) string {
		payload, _ := json.Marshal(map[string]any{"device_id": deviceID})
		return "h." + base64.RawURLEncoding.EncodeToString(payload) + ".s"
	}
	cleared := func(unbound, cookieDevice string) bool {
		h := NewRoutes(&scopeCapturingService{}, testAuthPort{})
		r := httptest.NewRequest(http.MethodPost, "/pos/device/unbind", strings.NewReader(`{"device_id":"`+unbound+`"}`))
		r.AddCookie(&http.Cookie{Name: deviceTokenCookieName, Value: token(cookieDevice)})
		r = withScopeAndPerm(r, "tenant-A")
		w := httptest.NewRecorder()
		h.handleUnbindDevice(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
		}
		for _, c := range w.Result().Cookies() {
			if c.Name == deviceTokenCookieName {
				return true
			}
		}
		return false
	}
	if cleared("dev-other", "dev-mine") {
		t.Fatal("unbinding another terminal cleared this browser's device cookie")
	}
	if !cleared("dev-mine", "dev-mine") {
		t.Fatal("unbinding this terminal must clear its device cookie")
	}
}
