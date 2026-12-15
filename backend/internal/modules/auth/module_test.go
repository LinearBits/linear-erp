package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestNewModule_BackfillsUserLookupCapabilityFromServiceRepo(t *testing.T) {
	userRepo := &stubUserRepo{
		usersByID: map[string]*types.User{
			"user-1": {
				ID:       "user-1",
				TenantID: "tenant-1",
				Email:    "u@example.com",
				FullName: "User One",
				Status:   "active",
			},
		},
		usersByEmail: map[string]*types.User{
			"u@example.com": {
				ID:       "user-1",
				TenantID: "tenant-1",
				Email:    "u@example.com",
				FullName: "User One",
				Status:   "active",
			},
		},
	}

	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	deps := testDeps(repo, nil, platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 0))
	svc := NewServices(deps, userRepo)
	mod := NewModule(deps, svc, nil)

	capReg := pluginkit.NewServiceRegistry()
	mod.RegisterCapabilities(capReg, nil)

	port, err := pluginkit.ResolveCapability(context.Background(), capReg, pluginkit.UserLookupCapability)
	if err != nil {
		t.Fatalf("resolve user lookup capability: %v", err)
	}

	userMap, err := port.FindByID(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if userMap["email"] != "u@example.com" {
		t.Fatalf("email = %v, want u@example.com", userMap["email"])
	}
}

// Without Redis the handoff codes live in the handler. /auth/handoff is a
// protected route and /auth/handoff/redeem a public one, so both route groups
// must be served by the same handler or a code can never be redeemed.
func TestModule_HandoffCodeIsRedeemableWithoutRedis(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 15*time.Minute)
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	deps := testDeps(repo, nil, jwtMgr)
	deps.Config.LoginRateLimit = 60
	mod := NewModule(deps, NewServices(deps, &stubUserRepo{}), nil)

	protected, public := chi.NewRouter(), chi.NewRouter()
	mod.RegisterRoutes(protected)
	mod.RegisterPublicRoutes(public)

	claims := platformauth.AccessClaims("user-1", "tenant-1", "u@example.com", "manager")
	token, err := jwtMgr.GenerateTokenFromClaims(claims)
	if err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRequest(http.MethodPost, "/auth/handoff", nil)
	create.Header.Set("Authorization", "Bearer "+token)
	create = create.WithContext(platformhttp.WithClaimsForTest(create.Context(), claims))
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, create)
	var created struct {
		Data struct {
			HandoffCode string `json:"handoff_code"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Data.HandoffCode == "" {
		t.Fatalf("create handoff code: status %d body %s", rec.Code, rec.Body.String())
	}

	redeem := httptest.NewRequest(http.MethodPost, "/auth/handoff/redeem",
		strings.NewReader(`{"handoff_code":"`+created.Data.HandoffCode+`"}`))
	redeem.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	public.ServeHTTP(rec, redeem)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), token) {
		t.Fatalf("redeem handoff code: status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestModule_EmbeddedModeOmitsLegacyStandaloneAuthRoutes(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", 15*time.Minute)
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	deps := testDeps(repo, nil, jwtMgr)
	deps.Embedded = true
	mod := NewModule(deps, NewServices(deps, &stubUserRepo{}), nil)

	protected, public := chi.NewRouter(), chi.NewRouter()
	mod.RegisterRoutes(protected)
	mod.RegisterPublicRoutes(public)

	for _, tc := range []struct {
		router *chi.Mux
		method string
		path   string
	}{
		{protected, http.MethodPost, "/auth/handoff"},
		{protected, http.MethodPost, "/auth/change-password"},
		{protected, http.MethodPost, "/auth/admin/jwt/rotate"},
		{protected, http.MethodPost, "/auth/admin/oidc/config"},
		{public, http.MethodPost, "/auth/login"},
		{public, http.MethodPost, "/auth/refresh"},
		{public, http.MethodPost, "/auth/session-logout"},
		{public, http.MethodGet, "/auth/oidc/config"},
		{public, http.MethodPost, "/auth/oidc/callback"},
		{public, http.MethodPost, "/auth/oidc/mfa"},
		{public, http.MethodPost, "/auth/handoff/redeem"},
	} {
		rec := httptest.NewRecorder()
		tc.router.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("embedded %s %s = %d, want 404/405", tc.method, tc.path, rec.Code)
		}
	}

	for _, tc := range []struct {
		router *chi.Mux
		method string
		path   string
	}{
		{protected, http.MethodGet, "/auth/me"},
		{protected, http.MethodPost, "/auth/switch-company"},
		{protected, http.MethodPost, "/auth/switch-role"},
		{public, http.MethodPost, "/public-settings"},
	} {
		rec := httptest.NewRecorder()
		tc.router.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code == http.StatusNotFound {
			t.Fatalf("embedded %s %s = 404, expected route mounted", tc.method, tc.path)
		}
	}
}
