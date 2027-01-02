package interviewcanvas

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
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

func TestIssueWSTicketSupportsCookieAuthenticatedUsers(t *testing.T) {
	jwtMgr := platformauth.NewJWTManager("test-ws-ticket-secret-key-32-bytes!", time.Minute)
	allow := interviewAuthorization{check: func(context.Context, string, string) error { return nil }}
	h := NewHandler(nil, jwtMgr, nil, nil, recruitmentEnabled, allow)

	caller := &claims.Claims{
		UserID:       "cookie-user-1",
		TenantID:     "t1",
		CompanyID:    "c1",
		Role:         "hr",
		RoleID:       "role-hr",
		BaseRoleType: "employee",
	}
	req := httptest.NewRequest(http.MethodPost, "/interview-canvas/ws-ticket", nil)
	req = req.WithContext(platformhttp.WithAuthenticatedClaimsContext(req.Context(), caller))
	rec := httptest.NewRecorder()
	h.IssueWSTicket(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("IssueWSTicket status = %d body=%s", rec.Code, rec.Body.String())
	}
	var body struct {
		Data struct {
			Ticket string `json:"ticket"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Data.Ticket == "" {
		t.Fatalf("invalid ticket response: %v %q", err, rec.Body.String())
	}
	rawJWT, ok := platformhttp.ConsumeWSTicket(body.Data.Ticket)
	if !ok {
		t.Fatal("issued ws ticket not accepted by ConsumeWSTicket")
	}
	verified, err := jwtMgr.ValidateToken(context.Background(), rawJWT)
	if err != nil {
		t.Fatalf("ticket JWT invalid: %v", err)
	}
	if verified.UserID != caller.UserID || verified.TenantID != caller.TenantID || verified.CompanyID != caller.CompanyID {
		t.Fatalf("verified claims mismatch: %+v", verified)
	}

	deniedH := NewHandler(nil, jwtMgr, nil, nil, recruitmentEnabled, interviewAuthorization{
		check: func(context.Context, string, string) error { return apperr.Forbidden("denied") },
	})
	deniedRouter := chi.NewRouter()
	deniedH.MountAuthed(deniedRouter)
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/interview-canvas/ws-ticket", nil)
	req2 = req2.WithContext(platformhttp.WithAuthenticatedClaimsContext(req2.Context(), caller))
	deniedRouter.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("denied IssueWSTicket status = %d, want 403", rec2.Code)
	}
}

func TestCreateSessionRequiresCompanyScope(t *testing.T) {
	allow := interviewAuthorization{check: func(context.Context, string, string) error { return nil }}
	h := NewHandler(nil, nil, nil, nil, recruitmentEnabled, allow)
	req := httptest.NewRequest(http.MethodPost, "/interview-canvas/sessions", bytes.NewBufferString(`{"title":"Interview Room"}`))
	req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", UserID: "u1"}))
	rec := httptest.NewRecorder()
	h.CreateSession(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("CreateSession without company_id status = %d, want 400 body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateSessionRejectsJSONNullAndNormalizeJSONHandlesNull(t *testing.T) {
	if got := string(normalizeJSON(json.RawMessage("null"), "{}")); got != "{}" {
		t.Fatalf("normalizeJSON(null, {}) = %q", got)
	}
	if got := string(normalizeJSON(json.RawMessage(" null "), "[]")); got != "[]" {
		t.Fatalf("normalizeJSON(null, []) = %q", got)
	}

	allow := interviewAuthorization{check: func(context.Context, string, string) error { return nil }}
	h := NewHandler(nil, nil, nil, nil, recruitmentEnabled, allow)
	router := chi.NewRouter()
	h.MountAuthed(router)

	for _, payload := range []string{`{"canvas":null}`, `{"canvas":[]}`, `{"questions":null}`, `{"questions":{}}`, `{"rubric":null}`} {
		req := httptest.NewRequest(http.MethodPatch, "/interview-canvas/sessions/s1", bytes.NewBufferString(payload))
		req = req.WithContext(tenant.WithScope(req.Context(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"}))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("payload %s returned status %d, want 400 body=%s", payload, rec.Code, rec.Body.String())
		}
	}
}
