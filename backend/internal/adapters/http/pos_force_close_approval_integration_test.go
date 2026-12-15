//go:build integration

package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	authcap "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	authfunctions "github.com/LinearBits/linear-erp/internal/modules/auth/functions"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type forceCloseTestOutbox struct{ fail bool }

func (o forceCloseTestOutbox) Enqueue(context.Context, events.Event) error {
	if o.fail {
		return errors.New("force-close rollback probe")
	}
	return nil
}

func TestPOSManagerApprovedForceCloseHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	userID, employeeID, managerID, managerEmployeeID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "POS force close tenant", "POS force close company")
	approval.SetSigningSecret("pos-manager-force-close-http")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })
	hash, err := bcrypt.GenerateFromPassword([]byte("4242"), bcrypt.MinCost)
	require.NoError(t, err)
	for _, user := range []struct{ id, employee, role string }{{userID, employeeID, "cashier"}, {managerID, managerEmployeeID, "manager"}} {
		_, err = db.Exec(ctx, `INSERT INTO users (id,tenant_id,email,password_hash,status) VALUES ($1,$2,$3,$4,'active')`, user.id, tenantID, user.id+"@example.test", string(hash))
		require.NoError(t, err)
		_, err = db.Exec(ctx, `INSERT INTO employees (id,tenant_id,company_id,user_id,first_name,employment_status,pos_role,pos_pin_hash) VALUES ($1,$2,$3,$4,'Force close','active',$5,$6)`, user.employee, tenantID, companyID, user.id, user.role, string(hash))
		require.NoError(t, err)
		_, err = db.Exec(ctx, `INSERT INTO user_roles (id,tenant_id,company_id,auth_user_id,role_type,is_active,status) VALUES ($1,$2,$3,$4,$5,true,'active')`, uuid.NewString(), tenantID, companyID, user.id, user.role)
		require.NoError(t, err)
	}
	entityRepo := repository.NewPostgresEntityRepository(db)
	crudPort := crud.NewCRUDPort(entityRepo)
	authorizer := authcap.NewAuthorizationPort(crudPort, authcap.NewAuthcorePermissionEngine())
	registry := pluginkit.NewServiceRegistry()
	registry.Register(plugincaps.CapAuthorization, authorizer)
	registry.Register(plugincaps.CapUserLookup, authcap.NewUserLookupPort(authrepo.NewUserRepository(db)))
	registry.Register(plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(crudPort))
	registry.Register(plugincaps.CapFinanceLookup, plugincaps.NewCRUDFinanceLookup(crudPort))
	limiter := resilience.NewInMemoryRateLimiter()
	t.Cleanup(limiter.Stop)
	credentialService := credentials.NewService(credentials.Deps{
		Users: authrepo.NewUserRepository(db), CRUD: crudPort, HR: plugincaps.NewCRUDHRLookup(crudPort),
		Registry: registry, RateLimiter: limiter, Audit: audit.NullWriter{},
	})
	manager := authcore.NewJWTManager("pos-force-close-jwt-test", time.Hour)
	token, err := manager.GenerateTokenFromClaimsWithTTL(&authcore.Claims{UserID: userID, TenantID: tenantID, CompanyID: companyID, Role: "pos_cashier"}, time.Hour)
	require.NoError(t, err)
	claims, err := manager.ValidateToken(ctx, token)
	require.NoError(t, err)
	caller := tenant.WithScope(context.WithValue(ctx, authcore.ClaimsContextKey, claims), tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: userID, Role: "pos_cashier"})
	makeHandler := func(fail bool) http.Handler {
		deps := depstest.Complete(pluginkit.ServiceDeps{Config: testutil.Config(), DB: db, CRUD: crudPort, Registry: registry, TxMgr: typedrepo.NewTxManager(db), Outbox: forceCloseTestOutbox{fail: fail}})
		svc := posservice.NewService(deps, posrepo.NewRepository(db))
		functionsRegistry := functions.NewRegistry()
		posservice.RegisterFunctions(functionsRegistry, svc, deps)
		authfunctions.RegisterFunctions(functionsRegistry, authfunctions.Deps{Credentials: credentialService})
		handler, err := adaptershttp.NewFunctionHandlerWithDeps(adaptershttp.FunctionHandlerDeps{Repo: entityRepo, Registry: functionsRegistry, Authz: authorizer})
		require.NoError(t, err)
		return handler.Routes()
	}
	handler := makeHandler(false)
	invoke := func(handler http.Handler, callCtx context.Context, function string, payload map[string]any) *httptest.ResponseRecorder {
		body, err := json.Marshal(payload)
		require.NoError(t, err)
		request := httptest.NewRequest(http.MethodPost, "/"+function, bytes.NewReader(body)).WithContext(callCtx)
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	seedSession := func() (string, string) {
		registerID, sessionID := uuid.NewString(), uuid.NewString()
		_, err := db.Exec(ctx, `INSERT INTO registers (id,tenant_id,company_id,name,status,current_balance) VALUES ($1,$2,$3,'Force close','open',100)`, registerID, tenantID, companyID)
		require.NoError(t, err)
		_, err = db.Exec(ctx, `INSERT INTO cashier_sessions (id,tenant_id,company_id,register_id,cashier_id,status,opening_balance,opened_at) VALUES ($1,$2,$3,$4,$5,'open',100,now())`, sessionID, tenantID, companyID, registerID, employeeID)
		require.NoError(t, err)
		return registerID, sessionID
	}
	issue := func(action, sessionID string) string {
		response := invoke(handler, caller, "verifyEmployeePIN", map[string]any{"pin": "4242", "employee_id": managerEmployeeID, "company_id": companyID, "approver_role_filter": "approver", "approval_action": action, "approval_resource_id": sessionID})
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var envelope struct {
			Data struct {
				Data map[string]any `json:"data"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &envelope))
		approvalToken, ok := envelope.Data.Data["approval_token"].(string)
		require.True(t, ok, response.Body.String())
		return approvalToken
	}
	closePayload := func(sessionID, approvalToken string) map[string]any {
		return map[string]any{"action": "force_close_session", "session_id": sessionID, "approval_token": approvalToken, "updates": map[string]any{"notes": "Force closed: approved recovery", "closed_by": "spoof"}}
	}
	assertOpen := func(registerID, sessionID string) {
		var status, registerStatus string
		var balance float64
		require.NoError(t, db.QueryRow(ctx, `SELECT status FROM cashier_sessions WHERE id=$1`, sessionID).Scan(&status))
		require.NoError(t, db.QueryRow(ctx, `SELECT status,current_balance FROM registers WHERE id=$1`, registerID).Scan(&registerStatus, &balance))
		require.Equal(t, "open", status)
		require.Equal(t, "open", registerStatus)
		require.Equal(t, 100.0, balance)
		for _, table := range []string{"cash_movements", "end_of_day_snapshots"} {
			var count int
			require.NoError(t, db.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE session_id=$1", sessionID).Scan(&count))
			require.Zero(t, count)
		}
	}
	t.Run("company and tenant-wide manager authority remain scoped", func(t *testing.T) {
		otherCompanyID := uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompanyID, "POS force close tenant", "Other POS force close company")
		otherRoleID, tenantRoleID := uuid.NewString(), uuid.NewString()
		_, err := db.Exec(ctx, `INSERT INTO user_roles (id,tenant_id,company_id,auth_user_id,role_type,is_active,status) VALUES ($1,$2,$3,$4,'cashier',true,'active')`, otherRoleID, tenantID, otherCompanyID, managerID)
		require.NoError(t, err)
		defer func() {
			_, err := db.Exec(ctx, `DELETE FROM user_roles WHERE id IN ($1,$2)`, otherRoleID, tenantRoleID)
			require.NoError(t, err)
		}()
		counter, ok := authorizer.(plugincaps.CompanyApproverCounter)
		require.True(t, ok)
		request := func(company string) plugincaps.AuthorizeRequest {
			return plugincaps.AuthorizeRequest{UserID: managerID, TenantID: tenantID, CompanyID: company, Resource: "pos", Action: "admin"}
		}
		for _, scope := range []struct {
			company string
			allowed bool
			count   int
		}{{companyID, true, 1}, {otherCompanyID, false, 0}} {
			authority := authorizer.Authorize(caller, request(scope.company))
			require.Equal(t, scope.allowed, authority.Allowed, authority.Reason)
			req := request(scope.company)
			req.UserID = userID
			count, err := counter.CountCompanyApprovers(caller, req, 5)
			require.NoError(t, err)
			require.Equal(t, scope.count, count)
		}
		foreign := request(companyID)
		foreign.TenantID = uuid.NewString()
		require.False(t, authorizer.Authorize(caller, foreign).Allowed)
		_, err = db.Exec(ctx, `INSERT INTO user_roles (id,tenant_id,auth_user_id,role_type,is_active,status) VALUES ($1,$2,$3,'manager',true,'active')`, tenantRoleID, tenantID, managerID)
		require.NoError(t, err)
		for _, company := range []string{companyID, otherCompanyID} {
			authority := authorizer.Authorize(caller, request(company))
			require.True(t, authority.Allowed, authority.Reason)
			req := request(company)
			req.UserID = userID
			count, err := counter.CountCompanyApprovers(caller, req, 5)
			require.NoError(t, err)
			require.Equal(t, 1, count)
		}
	})
	t.Run("wrong action and resource preserve session", func(t *testing.T) {
		for _, binding := range []struct{ action, resource string }{{approval.ActionCloseSession, ""}, {approval.ActionForceCloseSession, uuid.NewString()}} {
			registerID, sessionID := seedSession()
			resource := binding.resource
			if resource == "" {
				resource = sessionID
			}
			response := invoke(handler, caller, "sessionOperations", closePayload(sessionID, issue(binding.action, resource)))
			require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
			assertOpen(registerID, sessionID)
		}
	})
	t.Run("cross company preserves session", func(t *testing.T) {
		registerID, sessionID := seedSession()
		approvalToken := issue(approval.ActionForceCloseSession, sessionID)
		cross := tenant.WithScope(caller, tenant.Scope{TenantID: tenantID, CompanyID: "other-company", UserID: userID, Role: "pos_cashier"})
		response := invoke(handler, cross, "sessionOperations", closePayload(sessionID, approvalToken))
		require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
		assertOpen(registerID, sessionID)
	})
	t.Run("revoked manager authority preserves session", func(t *testing.T) {
		registerID, sessionID := seedSession()
		approvalToken := issue(approval.ActionForceCloseSession, sessionID)
		_, err := db.Exec(ctx, `UPDATE user_roles SET is_active=false WHERE auth_user_id=$1 AND company_id=$2`, managerID, companyID)
		require.NoError(t, err)
		defer func() {
			_, err := db.Exec(ctx, `UPDATE user_roles SET is_active=true WHERE auth_user_id=$1 AND company_id=$2`, managerID, companyID)
			require.NoError(t, err)
		}()
		response := invoke(handler, caller, "sessionOperations", closePayload(sessionID, approvalToken))
		require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
		assertOpen(registerID, sessionID)
	})
	t.Run("rollback preserves approval then manager closes requester drawer", func(t *testing.T) {
		registerID, sessionID := seedSession()
		approvalToken := issue(approval.ActionForceCloseSession, sessionID)
		binding, err := approval.Verify(approvalToken, tenantID, companyID, time.Now())
		require.NoError(t, err)
		response := invoke(makeHandler(true), caller, "sessionOperations", closePayload(sessionID, approvalToken))
		require.Equal(t, http.StatusInternalServerError, response.Code, response.Body.String())
		assertOpen(registerID, sessionID)
		var count int
		require.NoError(t, db.QueryRow(ctx, `SELECT count(*) FROM approval_token_nonces WHERE nonce=$1`, binding.Nonce).Scan(&count))
		require.Zero(t, count)
		response = invoke(handler, caller, "sessionOperations", closePayload(sessionID, approvalToken))
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var status, closer string
		var balance, variance *float64
		require.NoError(t, db.QueryRow(ctx, `SELECT status,closed_by,closing_balance,variance FROM cashier_sessions WHERE id=$1`, sessionID).Scan(&status, &closer, &balance, &variance))
		require.Equal(t, "force_closed", status)
		require.Equal(t, managerID, closer)
		require.Nil(t, balance)
		require.Nil(t, variance)
		require.NoError(t, db.QueryRow(ctx, `SELECT count(*) FROM approval_token_nonces WHERE nonce=$1`, binding.Nonce).Scan(&count))
		require.Equal(t, 1, count)
		_, err = db.Exec(ctx, `UPDATE cashier_sessions SET status='open', closed_at=NULL WHERE id=$1`, sessionID)
		require.NoError(t, err)
		response = invoke(handler, caller, "sessionOperations", closePayload(sessionID, approvalToken))
		require.Equal(t, http.StatusForbidden, response.Code, response.Body.String())
	})
}
