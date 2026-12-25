//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	authmodule "github.com/LinearBits/linear-erp/internal/modules/auth"
	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// An access token carries its role. When an administrator demotes a member,
// the member's current access token must stop working at once (not live on
// until it expires), and their next refresh must carry the role they now hold,
// without signing them out.
func TestAccessReview_DemotionEndsTheMembersAccessToken(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)

	tenantID, companyID := uuid.NewString(), uuid.NewString()
	adminID, memberID, assignmentID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	memberEmail := "access-review-" + memberID + "@test.com"
	const password = "Access-Review-1!"

	t.Cleanup(func() {
		bg := context.Background()
		for _, step := range []struct{ query, id string }{
			{`DELETE FROM user_sessions WHERE tenant_id = $1`, tenantID},
			{`DELETE FROM audit_logs WHERE tenant_id = $1`, tenantID},
			{`DELETE FROM event_outbox WHERE tenant_id = $1`, tenantID},
			{`DELETE FROM user_roles WHERE tenant_id = $1`, tenantID},
			{`DELETE FROM workspace_members WHERE tenant_id = $1`, tenantID},
			{`DELETE FROM companies WHERE id = $1`, companyID},
			{`DELETE FROM tenants WHERE id = $1`, tenantID},
		} {
			if _, err := db.Exec(bg, step.query, step.id); err != nil {
				t.Errorf("cleanup %q: %v", step.query, err)
			}
		}
	})
	if _, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Access Review Tenant')`, tenantID); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Access Review Company', 'USD')`,
		companyID, tenantID); err != nil {
		t.Fatalf("insert company: %v", err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	userRepo := authrepo.NewUserRepository(db)
	writeCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	for _, u := range []*types.User{
		{ID: adminID, TenantID: tenantID, Email: "access-review-" + adminID + "@test.com", PasswordHash: string(hash), FullName: "Admin", Status: "active"},
		{ID: memberID, TenantID: tenantID, Email: memberEmail, PasswordHash: string(hash), FullName: "Member", Status: "active"},
	} {
		if err := userRepo.Create(writeCtx, u); err != nil {
			t.Fatalf("create user: %v", err)
		}
	}
	if _, err := db.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, is_default, created_at, updated_at)
		VALUES ($1, $2, $3, NULL, 'tenant_admin', true, true, NOW(), NOW()),
		       ($4, $5, $3, $6, 'manager', true, true, NOW(), NOW())`,
		uuid.NewString(), adminID, tenantID, assignmentID, memberID, companyID); err != nil {
		t.Fatalf("insert roles: %v", err)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	jwtMgr := platformauth.NewJWTManager("integration-test-secret", time.Hour)
	authSvc := authmodule.NewServices(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
		Config:   testutil.Config(),
		JWT:      jwtMgr,
		EventBus: events.NewBus(),
		Audit:    crud.NewRepoAuditWriter(entityRepo),
		TxMgr:    typedrepo.NewTxManager(db),
	}),
		userRepo,
		authmodule.WithRefreshStore(platformauth.NewMemoryRefreshTokenStore()),
		authmodule.WithCompanyAccess(dbgen.New(db)))
	authHandler := authhttp.NewAuthHandler(authSvc.HTTPDeps(), jwtMgr, nil)

	r := chi.NewRouter()
	r.Post("/auth/login", authHandler.HandleLogin)
	r.Post("/auth/refresh", authHandler.HandleRefreshToken)
	r.Group(func(r chi.Router) {
		r.Use(platformhttp.AuthMiddleware(jwtMgr))
		r.Use(platformhttp.TenantScopeMiddleware(nil))
		r.Get("/auth/me", authHandler.HandleMe)
	})
	send := func(method, path string, body any, token string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	accessToken := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		var resp struct {
			Data struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if resp.Data.AccessToken == "" {
			t.Fatalf("no access token in %d: %s", rec.Code, rec.Body.String())
		}
		return resp.Data.AccessToken
	}

	login := send(http.MethodPost, "/auth/login", map[string]string{"email": memberEmail, "password": password}, "", nil)
	if login.Code != http.StatusOK {
		t.Fatalf("login: %d %s", login.Code, login.Body.String())
	}
	oldToken := accessToken(login)
	if rec := send(http.MethodGet, "/auth/me", nil, oldToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("me before the demotion: %d %s", rec.Code, rec.Body.String())
	}

	// The revoke-before instant has second precision against the token's
	// issued-at, so the demotion happens in a later second than the login.
	time.Sleep(1100 * time.Millisecond)
	adminCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: adminID, Role: "tenant_admin"})
	cashier := "cashier"
	if _, err := authSvc.RBAC.UpdateUserRoleAssignment(adminCtx, types.UpdateUserRoleAssignmentRequest{
		AssignmentID: assignmentID, RoleType: &cashier,
	}); err != nil {
		t.Fatalf("demote: %v", err)
	}
	if rec := send(http.MethodGet, "/auth/me", nil, oldToken, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("me with the pre-demotion token: %d, want 401", rec.Code)
	}

	time.Sleep(1100 * time.Millisecond)
	refreshed := send(http.MethodPost, "/auth/refresh", map[string]string{}, "", login.Result().Cookies())
	if refreshed.Code != http.StatusOK {
		t.Fatalf("refresh after the demotion: %d %s", refreshed.Code, refreshed.Body.String())
	}
	newToken := accessToken(refreshed)
	claims, err := jwtMgr.ValidateToken(ctx, newToken)
	if err != nil {
		t.Fatalf("refreshed token: %v", err)
	}
	if claims.Role != "cashier" {
		t.Fatalf("refreshed role = %q, want cashier", claims.Role)
	}
	if rec := send(http.MethodGet, "/auth/me", nil, newToken, nil); rec.Code != http.StatusOK {
		t.Fatalf("me with the refreshed token: %d %s", rec.Code, rec.Body.String())
	}
}
