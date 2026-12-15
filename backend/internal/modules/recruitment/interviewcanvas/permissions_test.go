package interviewcanvas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type interviewAuthorization struct {
	authztest.DenyAll
	check func(context.Context, string, string) error
}

func (a interviewAuthorization) CheckPermission(ctx context.Context, resource, action string) error {
	return a.check(ctx, resource, action)
}

func TestInterviewRoutesRequirePermissionsBeforeAccessingRecords(t *testing.T) {
	cases := []struct{ method, path, action string }{
		{http.MethodGet, "/interview-canvas/sessions", "view"},
		{http.MethodGet, "/interview-canvas/sessions/session", "view"},
		{http.MethodPost, "/interview-canvas/sessions", "create"},
		{http.MethodPatch, "/interview-canvas/sessions/session", "edit"},
		{http.MethodPost, "/interview-canvas/sessions/session/end", "edit"},
		{http.MethodPost, "/interview-canvas/sessions/session/reopen", "edit"},
		{http.MethodPost, "/interview-canvas/sessions/session/rotate-token", "edit"},
	}
	for _, tc := range cases {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			checked := false
			h := NewHandler(nil, nil, nil, nil, recruitmentEnabled, interviewAuthorization{check: func(_ context.Context, resource, action string) error {
				checked = true
				if resource != interviewPermissionResource || action != tc.action {
					t.Fatalf("unexpected permission: %s:%s", resource, action)
				}
				return apperr.Forbidden("denied")
			}})
			router := chi.NewRouter()
			h.MountAuthed(router)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))
			if !checked || response.Code != http.StatusForbidden {
				t.Fatalf("checked=%v status=%d", checked, response.Code)
			}
		})
	}
}

func TestInterviewSessionsRejectInvalidPagesBeforeQuery(t *testing.T) {
	h := &Handler{}
	for _, page := range []string{"0", "-1", "bad", "1000001"} {
		response := httptest.NewRecorder()
		h.ListSessions(response, httptest.NewRequest(http.MethodGet, "/interview-canvas/sessions?page="+page, nil))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("page %q returned %d", page, response.Code)
		}
	}
}

func TestInterviewerWebsocketRejectsGuestOrForeignIdentity(t *testing.T) {
	cases := map[string]*claims.Claims{
		"missing":         nil,
		"candidate":       {UserID: "forged-staff", TenantID: "tenant", Role: "candidate"},
		"no staff user":   {TenantID: "tenant", Role: "tenant_admin"},
		"foreign company": {UserID: "staff", TenantID: "tenant", CompanyID: "other", Role: "tenant_admin"},
		"foreign tenant":  {UserID: "staff", TenantID: "other", Role: "tenant_admin"},
	}
	for name, caller := range cases {
		t.Run(name, func(t *testing.T) {
			h := &Handler{authz: interviewAuthorization{check: func(context.Context, string, string) error {
				t.Fatal("invalid identity reached authorization")
				return nil
			}}}
			if _, err := h.authorizeInterviewer(context.Background(), caller, "tenant", "company"); err == nil {
				t.Fatal("invalid staff identity was accepted")
			}
		})
	}
}

func TestInterviewerWebsocketUsesValidatedIdentityForEditPermission(t *testing.T) {
	caller := &claims.Claims{UserID: "staff", TenantID: "tenant", CompanyID: "company", Role: "custom", RoleID: "role", BaseRoleType: "employee"}
	checked := false
	h := &Handler{authz: interviewAuthorization{check: func(ctx context.Context, resource, action string) error {
		checked = true
		scope := tenant.FromContext(ctx)
		if scope.UserID != caller.UserID || scope.TenantID != caller.TenantID || scope.CompanyID != caller.CompanyID || scope.RoleID != caller.RoleID {
			t.Fatalf("incorrect trusted scope: %+v", scope)
		}
		if platformhttp.UserFromContext(ctx) != caller {
			t.Fatal("claims context retained a different identity")
		}
		if resource != interviewPermissionResource || action != "edit" {
			t.Fatalf("incorrect permission: %s:%s", resource, action)
		}
		return apperr.Forbidden("viewer cannot edit")
	}}}
	old := platformhttp.WithAuthenticatedClaimsContext(context.Background(), &claims.Claims{UserID: "old", Role: "tenant_admin"})
	if _, err := h.authorizeInterviewer(old, caller, "tenant", "company"); err == nil || !checked {
		t.Fatal("edit denial was ignored")
	}
	h.authz = interviewAuthorization{check: func(context.Context, string, string) error { return nil }}
	if _, err := h.authorizeInterviewer(context.Background(), caller, "tenant", "company"); err != nil {
		t.Fatalf("permitted interviewer rejected: %v", err)
	}
}

func TestInterviewReadOnlyResponseDoesNotExposeGuestCredential(t *testing.T) {
	h := &Handler{}
	row := &SessionRow{ID: "session", GuestToken: "secret", Title: "Interview"}
	dto := h.toReadDTO(row, false)
	if dto.GuestToken != "" || dto.ID != row.ID || dto.Title != row.Title {
		t.Fatalf("invalid viewer response: %+v", dto)
	}
	if got := h.toReadDTO(row, true).GuestToken; got != row.GuestToken {
		t.Fatal("editor guest credential was removed")
	}
}

// recruitmentEnabled reports recruitment enabled for every tenant.
func recruitmentEnabled(context.Context, string, string) bool { return true }
