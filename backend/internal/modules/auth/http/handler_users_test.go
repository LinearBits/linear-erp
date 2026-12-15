package authhttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

func TestAuthHandler_HandlePermissionRevision(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := reqWithAuthUser(httptest.NewRequest(http.MethodGet, "/auth/permission-revision", nil), "u1")
	req = reqWithAuthUser(req, "u1")
	claims := &platformauth.Claims{
		UserID: "u1", Role: "manager", RoleID: "r1", BaseRoleType: "manager",
		PermissionsHash: "abc123",
	}
	req = reqWithClaims(req, claims)
	w := httptest.NewRecorder()
	h.HandlePermissionRevision(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestAuthHandler_HandlePermissionRevision_Unauthenticated(t *testing.T) {
	h := authhttp.NewAuthHandler(handlerDeps(newStubAuthService()), nil, nil)
	req := httptest.NewRequest(http.MethodGet, "/auth/permission-revision", nil)
	w := httptest.NewRecorder()
	h.HandlePermissionRevision(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d", w.Code)
	}
}

func reqWithClaims(r *http.Request, claims *platformauth.Claims) *http.Request {
	return r.WithContext(withClaimsContext(r.Context(), claims))
}

func withClaimsContext(ctx context.Context, claims *platformauth.Claims) context.Context {
	return context.WithValue(ctx, platformauth.ClaimsContextKey, claims)
}

func TestAuthHandler_MeUsesAuthenticatedSessionRole(t *testing.T) {
	svc := newStubAuthService()
	svc.users = map[string]*types.User{"operator@example.test": {ID: "u1", RoleType: "cashier", CurrentSession: json.RawMessage(`{"role_type":"cashier","company_id":"old-company"}`)}}
	h := authhttp.NewAuthHandler(handlerDeps(svc), nil, nil)
	req := reqWithClaims(httptest.NewRequest(http.MethodGet, "/auth/me", nil), &platformauth.Claims{UserID: "u1", Role: "platform_admin"})
	w := httptest.NewRecorder()
	h.HandleMe(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var response struct {
		Data types.User `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Data.RoleType != "platform_admin" {
		t.Fatalf("role=%q", response.Data.RoleType)
	}
	var session map[string]any
	if err := json.Unmarshal(response.Data.CurrentSession, &session); err != nil {
		t.Fatal(err)
	}
	if session["role_type"] != "platform_admin" || session["company_id"] != "" {
		t.Fatalf("session=%v", session)
	}
	if svc.users["operator@example.test"].RoleType != "cashier" {
		t.Fatal("me must not mutate repository data")
	}
}
