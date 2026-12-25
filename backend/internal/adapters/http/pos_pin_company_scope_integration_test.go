//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	hridentity "github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	possessionhttp "github.com/LinearBits/linear-erp/internal/modules/pos_session/handlers/http"
	possessionservice "github.com/LinearBits/linear-erp/internal/modules/pos_session/service"
	possessiontypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestPOSPINSessionCompanyScopeIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	companyID := "pos-pin-company-" + uuid.NewString()
	registerID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "POS PIN scope tenant", "POS PIN scope company")
	t.Cleanup(func() {
		for _, table := range []string{"pos_audit_log", "pos_devices", "employees", "users", "registers", "tax_zones", "companies"} {
			_, _ = db.Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id = $1", tenantID)
		}
		_, _ = db.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	_, err := db.Exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'POS PIN scope register')`, registerID, tenantID, companyID)
	require.NoError(t, err)
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	jwtManager := authcore.NewJWTManager("pos-pin-company-scope-integration-secret", time.Hour)
	deps := depstest.Complete(pluginkit.ServiceDeps{
		Config: testutil.Config(), DB: db, Redis: rdb, JWT: jwtManager,
	})
	authorizer := authcapabilities.NewAuthorizationPort(nil, authcapabilities.NewAuthcorePermissionEngine())
	deps.Registry.Register(plugincaps.CapAuthorization, authorizer)
	// The till roster and PINs are HR's (hr.till_staff); without it every
	// PIN reads as not enrolled.
	pluginkit.RegisterCapability(deps.Registry, pluginkit.HRTillStaffCapability, hridentity.New(deps.DB))
	svc := possessionservice.NewService(deps)
	publicRouter := chi.NewRouter()
	possessionhttp.NewRoutes(svc, authorizer).MountPublic(publicRouter)
	adminCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: "company_admin"})
	bound, err := svc.BindDevice(adminCtx, tenantID, "pos-pin-admin", possessiontypes.BindDeviceRequest{RegisterID: registerID, CompanyID: "untrusted-company"}, "")
	require.NoError(t, err)

	for _, tc := range []struct{ employeeRole, tokenRole string }{
		{"cashier", possessiontypes.RoleCashier},
		{"supervisor", possessiontypes.RoleSupervisor},
		{"company_admin", possessiontypes.RolePosAdmin},
	} {
		t.Run(tc.employeeRole, func(t *testing.T) {
			userID := uuid.NewString()
			pinHash, err := bcrypt.GenerateFromPassword([]byte("1234"), bcrypt.MinCost)
			require.NoError(t, err)
			_, err = db.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, $4, 'active')`, userID, tenantID, userID+"@example.test", string(pinHash))
			require.NoError(t, err)
			_, err = db.Exec(ctx, `INSERT INTO employees (id, tenant_id, company_id, user_id, first_name, employment_status, pos_role, pos_pin_hash) VALUES ($1, $2, $3, $4, 'POS PIN scope', 'active', $5, $6)`, uuid.NewString(), tenantID, companyID, userID, tc.employeeRole, string(pinHash))
			require.NoError(t, err)
			callerCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: "untrusted-company"})
			legacyToken, err := jwtManager.GenerateTokenWithTTL(userID, tenantID, "", tc.tokenRole, 30*time.Minute)
			require.NoError(t, err)
			request := httptest.NewRequest(http.MethodPost, "/pos/sessions/cashier-login", strings.NewReader(`{"user_id":"`+userID+`","pin":"1234"}`)).WithContext(callerCtx)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", "Bearer "+legacyToken)
			request.AddCookie(&http.Cookie{Name: "lb_pos_device", Value: bound.DeviceToken})
			response := httptest.NewRecorder()
			publicRouter.ServeHTTP(response, request)
			require.Equal(t, http.StatusOK, response.Code, response.Body.String())
			var envelope struct {
				Data possessiontypes.CashierLoginResponse `json:"data"`
			}
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope))
			login := envelope.Data
			require.Equal(t, bound.DeviceID, login.DeviceID)
			require.NotEmpty(t, response.Result().Cookies())
			claims, err := jwtManager.ValidateToken(ctx, login.SessionToken)
			require.NoError(t, err)
			require.Equal(t, tenantID, claims.TenantID)
			require.Equal(t, companyID, claims.CompanyID)
			require.Equal(t, tc.tokenRole, claims.Role)
			if tc.tokenRole == possessiontypes.RoleSupervisor {
				require.True(t, login.EffectivePermissions["parkedorder"]["view"])
				require.True(t, login.EffectivePermissions["parkedorder"]["create"])
			}

			authorizedCtx := context.WithValue(ctx, authcore.ClaimsContextKey, claims)
			authorizedCtx = tenant.WithScope(authorizedCtx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, Role: claims.Role})
			require.NoError(t, authorizer.CheckPermission(authorizedCtx, "pos", plugincaps.ActionView))
			crossCompanyCtx := tenant.WithScope(authorizedCtx, tenant.Scope{TenantID: tenantID, CompanyID: "another-company", Role: claims.Role})
			require.True(t, apperr.IsForbidden(authorizer.CheckPermission(crossCompanyCtx, "pos", plugincaps.ActionView)))
			if tc.tokenRole == possessiontypes.RoleSupervisor {
				require.NoError(t, authorizer.CheckPermission(authorizedCtx, "parkedorder", plugincaps.ActionCreate))
				require.True(t, apperr.IsForbidden(authorizer.CheckPermission(crossCompanyCtx, "parkedorder", plugincaps.ActionCreate)))
			}
		})
	}
}

func TestPOSLegacyPINTokenRequiresCompany(t *testing.T) {
	for _, role := range []string{possessiontypes.RoleCashier, possessiontypes.RoleSupervisor, possessiontypes.RolePosAdmin} {
		for _, company := range []struct{ name, id string }{{"missing", ""}, {"whitespace", " \t "}} {
			t.Run(role+"/"+company.name, func(t *testing.T) {
				ctx := context.Background()
				manager := authcore.NewJWTManager("legacy-pos-company-scope-test-secret", time.Hour)
				token, err := manager.GenerateTokenFromClaimsWithTTL(&authcore.Claims{
					UserID: uuid.NewString(), TenantID: uuid.NewString(),
					Role: role, CompanyID: company.id,
				}, 30*time.Minute)
				require.NoError(t, err)
				claims, err := manager.ValidateToken(ctx, token)
				require.NoError(t, err)
				ctx = context.WithValue(ctx, authcore.ClaimsContextKey, claims)
				ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: claims.TenantID, CompanyID: "arbitrary-company", Role: role})
				require.True(t, apperr.IsForbidden(authcore.CheckPermission(ctx, "pos", authcore.ActionView)))
			})
		}
	}
}
