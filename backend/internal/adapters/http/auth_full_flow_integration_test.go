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

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/adapters/repository/dbgen"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	authmodule "github.com/LinearBits/linear-erp/internal/modules/auth"
	authhttp "github.com/LinearBits/linear-erp/internal/modules/auth/http"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

const (
	adminPassword   = "AdminPass1"
	cashierPassword = "CashierPass1"
)

// TestAuthFullHTTPFlow runs against a real database (testutil.IntegrationDatabaseURL).
// Covers: login success/failure, /auth/me with and without auth, refresh with Bearer,
// RBAC denial (non-admin cannot create users), admin can create user.
func TestAuthFullHTTPFlow(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	authIntTenantID := uuid.NewString()
	authIntCompanyID := uuid.NewString()
	authIntAdminID := uuid.NewString()
	authIntCashierID := uuid.NewString()
	authIntAdminEmpID := uuid.NewString()
	authIntCashierEmpID := uuid.NewString()
	adminEmail := "auth-int-admin-" + authIntTenantID + "@test.com"
	cashierEmail := "auth-int-cashier-" + authIntTenantID + "@test.com"

	db := testutil.OpenIntegrationPool(t, ctx)

	// Ensure tenant and users exist (idempotent: delete then insert so test is repeatable)
	_, _ = db.Exec(
		ctx,
		`DELETE FROM user_roles WHERE member_id IN (SELECT id FROM workspace_members WHERE tenant_id = $1)`,
		authIntTenantID,
	)
	_, _ = db.Exec(ctx, `DELETE FROM user_roles WHERE member_id IN ($1, $2)`, authIntAdminID, authIntCashierID)
	_, _ = db.Exec(ctx, `DELETE FROM workspace_members WHERE id IN ($1, $2)`, authIntAdminID, authIntCashierID)
	_, _ = db.Exec(ctx, `DELETE FROM workspace_members WHERE tenant_id = $1`, authIntTenantID)
	_, _ = db.Exec(
		ctx,
		`DELETE FROM employees WHERE tenant_id = $1 AND id IN ($2, $3)`,
		authIntTenantID,
		authIntAdminEmpID,
		authIntCashierEmpID,
	)
	_, _ = db.Exec(ctx, `DELETE FROM companies WHERE id = $1`, authIntCompanyID)
	_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, authIntTenantID)
	_, err := db.Exec(
		ctx,
		`INSERT INTO tenants (id, name) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`,
		authIntTenantID,
		"Auth Integration Tenant",
	)
	if err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	_, err = db.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, $3, 'USD') ON CONFLICT (id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id, name = EXCLUDED.name`,
		authIntCompanyID, authIntTenantID, "Auth Integration Company")
	if err != nil {
		t.Fatalf("insert company: %v", err)
	}
	_, err = db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, email, employment_status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'active')
		ON CONFLICT (id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id, company_id = EXCLUDED.company_id, full_name = EXCLUDED.full_name, email = EXCLUDED.email, employment_status = 'active'`,
		authIntAdminEmpID, authIntTenantID, authIntCompanyID, "Auth", "Admin", "Auth Admin", adminEmail)
	if err != nil {
		t.Fatalf("insert admin employee: %v", err)
	}
	_, err = db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, first_name, last_name, full_name, email, employment_status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'active')
		ON CONFLICT (id) DO UPDATE SET tenant_id = EXCLUDED.tenant_id, company_id = EXCLUDED.company_id, full_name = EXCLUDED.full_name, email = EXCLUDED.email, employment_status = 'active'`,
		authIntCashierEmpID, authIntTenantID, authIntCompanyID, "Auth", "Cashier", "Auth Cashier", cashierEmail)
	if err != nil {
		t.Fatalf("insert cashier employee: %v", err)
	}

	adminHash, _ := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	cashierHash, _ := bcrypt.GenerateFromPassword([]byte(cashierPassword), bcrypt.DefaultCost)

	userRepo := authrepo.NewUserRepository(db)
	if _, err := db.Exec(ctx, `DELETE FROM user_roles WHERE member_id IN ($1, $2)`, authIntAdminID, authIntCashierID); err != nil {
		t.Fatalf("cleanup user roles: %v", err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM workspace_members WHERE id IN ($1, $2) OR email IN ($3, $4)`, authIntAdminID, authIntCashierID, adminEmail, cashierEmail); err != nil {
		t.Fatalf("cleanup users: %v", err)
	}
	adminUser := &types.User{
		ID:           authIntAdminID,
		TenantID:     authIntTenantID,
		EmployeeID:   authIntAdminEmpID,
		Email:        adminEmail,
		PasswordHash: string(adminHash),
		FullName:     "Admin",
		Status:       "active",
	}
	cashierUser := &types.User{
		ID:           authIntCashierID,
		TenantID:     authIntTenantID,
		EmployeeID:   authIntCashierEmpID,
		Email:        cashierEmail,
		PasswordHash: string(cashierHash),
		FullName:     "Cashier",
		Status:       "active",
	}
	writeCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: authIntTenantID, CompanyID: authIntCompanyID})
	if err := userRepo.Create(writeCtx, adminUser); err != nil {
		t.Fatalf("create admin user: %v", err)
	}
	if err := userRepo.Create(writeCtx, cashierUser); err != nil {
		t.Fatalf("create cashier user: %v", err)
	}
	// Create user_roles for RBAC (role resolution at login)
	if _, err := db.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, NULL, 'tenant_admin', true, NOW(), NOW())
		ON CONFLICT (id) DO UPDATE SET role_type = 'tenant_admin'`, uuid.NewString(), authIntAdminID, authIntTenantID); err != nil {
		t.Fatalf("create admin user_roles: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, created_at, updated_at)
		VALUES ($1, $2, $3, NULL, 'cashier', true, NOW(), NOW())
		ON CONFLICT (id) DO UPDATE SET role_type = 'cashier'`, uuid.NewString(), authIntCashierID, authIntTenantID); err != nil {
		t.Fatalf("create cashier user_roles: %v", err)
	}

	entityRepo := repository.NewPostgresEntityRepository(db)
	queries := dbgen.New(db)
	eventBus := events.NewBus()
	auditWriter := crud.NewRepoAuditWriter(entityRepo)
	jwtMgr := platformauth.NewJWTManager("integration-test-secret", time.Hour)
	authSvc := authmodule.NewServices(httpTestDepsWith(crud.NewCRUDPort(entityRepo), pluginkit.ServiceDeps{
		Config:   testutil.Config(),
		JWT:      jwtMgr,
		EventBus: eventBus,
		Audit:    auditWriter,
		TxMgr:    typedrepo.NewTxManager(db),
	}),
		userRepo,
		authmodule.WithRefreshStore(platformauth.NewMemoryRefreshTokenStore()),
		authmodule.WithCompanyAccess(queries))
	authHandler := authhttp.NewAuthHandler(authSvc.HTTPDeps(), jwtMgr, nil)
	authMW := platformhttp.AuthMiddleware(jwtMgr)

	r := chi.NewRouter()
	r.Post("/auth/login", authHandler.HandleLogin)
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(platformhttp.TenantScopeMiddleware(nil))
		r.Get("/auth/me", authHandler.HandleMe)
		r.Post("/auth/refresh", authHandler.HandleRefreshToken)
	})

	loginAndExtractData := func(t *testing.T, email, password string) (map[string]any, *http.Response) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"email": email, "password": password})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		data, _ := resp["data"].(map[string]any)
		return data, rec.Result()
	}

	t.Run("login_success", func(t *testing.T) {
		data, _ := loginAndExtractData(t, adminEmail, adminPassword)
		accessToken, _ := data["access_token"].(string)
		if accessToken == "" {
			t.Error("expected access_token")
		}
		if data["user"] == nil {
			t.Error("expected user")
		}
	})

	t.Run("login_wrong_password", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{"email": adminEmail, "password": "wrong"})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("me_without_auth", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("me_with_auth", func(t *testing.T) {
		token, err := jwtMgr.GenerateTokenFromClaims(platformauth.AccessClaims(adminUser.ID, adminUser.TenantID, adminUser.Email, "tenant_admin"))
		if err != nil {
			t.Fatalf("generate token: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		data, _ := resp["data"].(map[string]any)
		user, _ := data["email"].(string)
		if user != adminEmail {
			t.Fatalf("expected email %s, got %v", adminEmail, data["email"])
		}
	})

	t.Run("refresh_with_token_body", func(t *testing.T) {
		loginData, loginResp := loginAndExtractData(t, adminEmail, adminPassword)
		token, _ := loginData["access_token"].(string)
		body, _ := json.Marshal(map[string]string{})
		req := httptest.NewRequest(http.MethodPost, "/auth/refresh", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		for _, c := range loginResp.Cookies() {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		data, _ := resp["data"].(map[string]any)
		if data["access_token"] == nil || data["access_token"] == "" {
			t.Fatalf("expected access_token in refresh response")
		}
	})

	t.Run("role_assignment_keeps_the_default_company_in_step", func(t *testing.T) {
		adminCtx := tenant.WithScope(ctx, tenant.Scope{
			TenantID: authIntTenantID, CompanyID: authIntCompanyID, UserID: authIntAdminID, Role: "tenant_admin",
		})
		cashierDefaults := func() (tenantID, companyID *string) {
			t.Helper()
			if err := db.QueryRow(ctx, `SELECT default_tenant_id::text, default_company_id FROM workspace_members WHERE id = $1`, authIntCashierID).
				Scan(&tenantID, &companyID); err != nil {
				t.Fatalf("read cashier defaults: %v", err)
			}
			return tenantID, companyID
		}

		if _, err := authSvc.RBAC.AssignUserRole(adminCtx, types.AssignUserRoleRequest{
			UserID: authIntCashierID, RoleType: "manager", CompanyID: authIntCompanyID,
		}); err != nil {
			t.Fatalf("assign a company role: %v", err)
		}
		defaultTenant, defaultCompany := cashierDefaults()
		if defaultTenant == nil || *defaultTenant != authIntTenantID || defaultCompany == nil || *defaultCompany != authIntCompanyID {
			t.Fatalf("defaults after the grant = tenant %v company %v, want the role's", defaultTenant, defaultCompany)
		}

		var assignmentID string
		if err := db.QueryRow(ctx, `SELECT id FROM user_roles WHERE member_id = $1 AND company_id = $2 AND deleted_at IS NULL`,
			authIntCashierID, authIntCompanyID).Scan(&assignmentID); err != nil {
			t.Fatalf("read the company assignment: %v", err)
		}
		if _, err := authSvc.RBAC.RevokeUserRole(adminCtx, types.RevokeUserRoleRequest{AssignmentID: assignmentID}); err != nil {
			t.Fatalf("revoke the company role: %v", err)
		}
		if _, defaultCompany = cashierDefaults(); defaultCompany != nil {
			t.Fatalf("default company after the revoke = %q, want none", *defaultCompany)
		}
	})
}
