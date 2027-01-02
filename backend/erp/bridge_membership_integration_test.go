//go:build integration

package erp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The first runtime fills a process-wide registry. Neither it nor the role
// policy loader may outlive the test pool they query.
func useOwnRecordServices(t *testing.T) {
	t.Helper()
	previousPolicy := platformauth.GetRolePolicyLoaderForInvalidation()
	t.Cleanup(func() { platformauth.SetRolePolicyLoader(previousPolicy) })
	previous := crud.DefaultRegistry()
	crud.SetDefaultRegistryForTest(nil)
	t.Cleanup(func() { crud.SetDefaultRegistryForTest(previous) })
}

func TestIntegrationRuntimeRestoresRolePolicy(t *testing.T) {
	before := platformauth.GetRolePolicyLoaderForInvalidation()
	t.Run("embedded runtime", func(t *testing.T) {
		openIntegrationRuntime(context.Background(), t)
		require.NotSame(t, before, platformauth.GetRolePolicyLoaderForInvalidation())
	})
	require.Same(t, before, platformauth.GetRolePolicyLoaderForInvalidation())
}

// openIntegrationRuntime boots the embedded ERP against INTEGRATION_DATABASE_URL
// (migrated), as Linear Pad mounts it.
func openIntegrationRuntime(ctx context.Context, t *testing.T) (*Runtime, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.OpenIntegrationPool(t, ctx)
	return openIntegrationRuntimeOn(ctx, t, pool, os.Getenv("INTEGRATION_DATABASE_URL")), pool
}

func openIntegrationRuntimeOn(ctx context.Context, t *testing.T, pool *pgxpool.Pool, dsn string) *Runtime {
	t.Helper()
	if os.Getenv("JWT_SECRET") == "" {
		t.Setenv("ALLOW_EPHEMERAL_JWT", "1")
	}
	if os.Getenv("APP_ENCRYPTION_KEY") == "" {
		t.Setenv("APP_ENCRYPTION_KEY", strings.Repeat("5a", 32))
	}
	useOwnRecordServices(t)
	rt, err := Open(ctx, Options{
		AppEnv:           "development",
		DatabaseURL:      dsn,
		OwnerDatabaseURL: dsn,
		AllowedOrigins:   []string{testOrigin},
		SharedDBPool:     pool,
		SignInMethods: func() []string {
			return []string{"password", "google", "github", "phone", "wallet"}
		},
		PadSessionResolver: func(_ context.Context, r *http.Request) (*PadIdentity, int, string) {
			email := strings.TrimSpace(r.Header.Get("X-Test-Pad-Email"))
			if email == "" {
				return nil, http.StatusUnauthorized, "missing session"
			}
			signedIn, _ := time.Parse(time.RFC3339, r.Header.Get("X-Test-Pad-Signed-In"))
			return &PadIdentity{
				ProfileID:     r.Header.Get("X-Test-Pad-Profile"),
				Email:         email,
				DisplayName:   email,
				EmailVerified: true,
				SignInMethod:  r.Header.Get("X-Test-Pad-Method"),
				SignedInAt:    signedIn,
			}, 0, ""
		},
	})
	require.NoError(t, err, "open ERP runtime")
	t.Cleanup(func() { _ = rt.Close(context.Background()) })
	return rt
}

// testOrigin is the LinearBits app origin the requests come from.
const testOrigin = "http://localhost:4491"

func uniqueEmail(prefix string) string {
	return prefix + "-" + strings.ToLower(uuid.NewString()[:8]) + "@example.com"
}

func seedInvitation(ctx context.Context, t *testing.T, pool *pgxpool.Pool, email, tenantID, companyID, role string, expires time.Time) string {
	t.Helper()
	inviter := uuid.NewString()
	_, err := pool.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'x', 'Workspace Owner', 'active', now(), now())`,
		inviter, tenantID, "owner-"+inviter[:8]+"@example.com")
	require.NoError(t, err, "insert inviter")
	// Accepting re-checks that the inviter may still grant the role.
	_, err = pool.Exec(ctx, `
		INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_default, is_active, status, assigned_date, created_at, updated_at)
		VALUES ($1, $2, $3::uuid, $4, 'company_admin', true, true, 'active', now(), now(), now())`,
		uuid.NewString(), inviter, tenantID, companyID)
	require.NoError(t, err, "grant inviter")
	id := uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO company_invitations (id, email, company_id, tenant_id, role, status, invited_by, token_hash, expires_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'pending', $6, $7, $8, now(), now())`,
		id, email, companyID, tenantID, role, inviter, "hash-"+id, expires)
	require.NoError(t, err, "insert invitation")
	return id
}

func newWorkspace(ctx context.Context, t *testing.T, pool *pgxpool.Pool, name string) (string, string) {
	t.Helper()
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, pool, tenantID, companyID, name, name+" HQ")
	return tenantID, companyID
}

func setTenantAppEnabled(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenantID, app string, enabled bool) {
	t.Helper()
	result, err := pool.Exec(ctx, `
		UPDATE tenant_modules SET enabled = $3, status = CASE WHEN $3 THEN 'active' ELSE 'cancelled' END
		WHERE tenant_id = $1 AND company_id IS NULL AND module_code = $2 AND deleted_at IS NULL`, tenantID, app, enabled)
	require.NoError(t, err)
	require.EqualValues(t, 1, result.RowsAffected(), "expected a workspace setting for %s", app)
}

func provision(ctx context.Context, rt *Runtime, email, store string) (*ProvisionWorkspaceResult, error) {
	rate, inclusive := 14.0, true
	return rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
		Email: email, DisplayName: "Member " + store, StoreName: store,
		Host:     strings.ToLower(strings.ReplaceAll(store, " ", "-")) + "-" + strings.ToLower(uuid.NewString()[:6]),
		Currency: "USD", Timezone: "UTC", Country: "Egypt",
		SalesTaxRate: &rate, PricesIncludeTax: &inclusive, OwnerPOSPIN: "1234",
	})
}

// openWorkspace makes an authenticated ERP request in tenantID directly via
// Pad's in-process session resolver (no intermediate handoff token).
func openWorkspace(ctx context.Context, t *testing.T, rt *Runtime, email, tenantID string, companyID ...string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context?surface=tenant", nil)
	req.Header.Set("X-Test-Pad-Email", email)
	req.Header.Set("X-Tenant-ID", tenantID)
	if len(companyID) > 0 {
		req.Header.Set("X-Company-ID", companyID[0])
	}
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	rt.Handler().ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, "bootstrap in %s: %s", tenantID, rec.Body.String())
}

// sessionClaimsIn is what a request in tenantID is signed in with.
func sessionClaimsIn(t *testing.T, rt *Runtime, email, tenantID string) *claims.Claims {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context", nil)
	req.Header.Set("X-Test-Pad-Email", email)
	req.Header.Set("X-Tenant-ID", tenantID)
	cl, err := rt.resolveRequestSessionClaims(req)
	require.NoError(t, err)
	require.NotNil(t, cl)
	return cl
}

// sessionCompanyIDs are the companies a request in tenantID is signed in with.
func sessionCompanyIDs(t *testing.T, rt *Runtime, email, tenantID string) []string {
	t.Helper()
	cl := sessionClaimsIn(t, rt, email, tenantID)
	ids := make([]string, 0, len(cl.Companies))
	for _, c := range cl.Companies {
		ids = append(ids, c.ID)
	}
	return ids
}

func workspaceAccounts(ctx context.Context, t *testing.T, rt *Runtime, email string) map[string]string {
	t.Helper()
	list, err := rt.ListWorkspacesForEmail(ctx, email)
	require.NoError(t, err)
	out := map[string]string{}
	for _, ws := range list {
		out[ws.TenantID] = ws.ERPUserID
	}
	return out
}

func TestLinearBitsMemberBelongsToManyWorkspaces(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)

	t.Run("a linked member keeps the workspace after changing email", func(t *testing.T) {
		profileID, originalEmail := uuid.NewString(), uniqueEmail("linked")
		_, err := pool.Exec(ctx, `INSERT INTO identity.users (id, email) VALUES ($1, $2)`, profileID, originalEmail)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.users WHERE id = $1`, profileID) })
		owned, err := rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
			ProfileID: profileID, Email: originalEmail, DisplayName: "Linked Member",
			StoreName: "Linked Store", Host: "linked-" + uuid.NewString()[:8], Currency: "USD", Timezone: "UTC",
		})
		require.NoError(t, err)

		newEmail := uniqueEmail("updated")
		_, err = pool.Exec(ctx, `UPDATE identity.users SET email = $2, display_name = $3 WHERE id = $1`, profileID, newEmail, "Renamed Member")
		require.NoError(t, err)
		rt.SyncPadProfile(ctx, profileID, newEmail, "Renamed Member")
		var fullName string
		require.NoError(t, pool.QueryRow(ctx, `SELECT full_name FROM workspace_members WHERE id = $1`, owned.ERPUserID).Scan(&fullName))
		require.Equal(t, "Renamed Member", fullName)
		workspaces, err := rt.ListWorkspacesForProfile(ctx, profileID, newEmail)
		require.NoError(t, err)
		require.Len(t, workspaces, 1)
		require.Equal(t, owned.TenantID, workspaces[0].TenantID)
		canCreate, err := rt.CanCreateWorkspaceForProfile(ctx, profileID, newEmail)
		require.NoError(t, err)
		require.True(t, canCreate, "default cap allows multiple workspaces")
		quota, err := rt.WorkspaceCreationQuotaForProfile(ctx, profileID, newEmail)
		require.NoError(t, err)
		require.Equal(t, 1, quota.Owned)
		require.GreaterOrEqual(t, quota.Limit, 2)
		require.True(t, quota.CanCreate)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context", nil)
		req.Header.Set("X-Test-Pad-Email", newEmail)
		req.Header.Set("X-Test-Pad-Profile", profileID)
		req.Header.Set("X-Tenant-ID", owned.TenantID)
		cl, err := rt.resolveRequestSessionClaims(req)
		require.NoError(t, err)
		require.NotNil(t, cl)
		require.Equal(t, owned.ERPUserID, cl.UserID)

		productID := uuid.NewString()
		sku := "SKU-" + productID[:8]
		_, err = pool.Exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, sku)
			VALUES ($1, $2, $3, 'Linked store product', $4)`, productID, owned.TenantID, owned.CompanyID, sku)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM products WHERE id = $1`, productID) })

		hits, err := rt.SearchWorkspaceEntities(ctx, profileID, newEmail, owned.TenantID, sku, 10)
		require.NoError(t, err)
		require.Len(t, hits, 1)
		require.Equal(t, "erp_product", hits[0].Kind)
		require.Equal(t, productID, hits[0].ID)
		require.Equal(t, owned.CompanyID, hits[0].CompanyID)
	})

	t.Run("a sales rep finds the orders they own", func(t *testing.T) {
		owned, err := provision(ctx, rt, uniqueEmail("search-owner"), "Search Store")
		require.NoError(t, err)
		profileID, repEmail := uuid.NewString(), uniqueEmail("search-rep")
		_, err = pool.Exec(ctx, `INSERT INTO identity.users (id, email) VALUES ($1, $2)`, profileID, repEmail)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.users WHERE id = $1`, profileID) })
		invite := seedInvitation(ctx, t, pool, repEmail, owned.TenantID, owned.CompanyID, "sales_rep", time.Now().Add(time.Hour))
		rep, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: profileID, Email: repEmail, InvitationID: invite})
		require.NoError(t, err)

		orderID, otherOrderID := uuid.NewString(), uuid.NewString()
		query := "Search-" + orderID[:8]
		_, err = pool.Exec(ctx, `INSERT INTO sales_orders (id, tenant_id, company_id, order_number, status, created_by)
			VALUES ($1, $2, $3, $4, 'pending', $5), ($6, $2, $3, $7, 'pending', $8)`,
			orderID, owned.TenantID, owned.CompanyID, query+"-1", rep.ERPUserID, otherOrderID, query+"-2", owned.ERPUserID)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM sales_orders WHERE id IN ($1, $2)`, orderID, otherOrderID)
		})

		hits, err := rt.SearchWorkspaceEntities(ctx, profileID, repEmail, owned.TenantID, query, 10)
		require.NoError(t, err)
		require.Len(t, hits, 1)
		require.Equal(t, "erp_order", hits[0].Kind)
		require.Equal(t, orderID, hits[0].ID)
		require.Equal(t, owned.CompanyID, hits[0].CompanyID)
	})

	t.Run("an owner joins another workspace and opens both", func(t *testing.T) {
		email := uniqueEmail("owner")
		owned, err := provision(ctx, rt, email, "Alpha Roasters")
		require.NoError(t, err)

		tenantB, companyB := newWorkspace(ctx, t, pool, "Beta Bakery")
		inv := seedInvitation(ctx, t, pool, strings.ToUpper(email), tenantB, companyB, "manager", time.Now().Add(time.Hour))
		listed, err := rt.ListInvitationsForEmail(ctx, email)
		require.NoError(t, err)
		require.Len(t, listed, 1)
		require.Equal(t, "Beta Bakery", listed[0].TenantName)

		res, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, DisplayName: "Owner Person", InvitationID: inv})
		require.NoError(t, err)
		require.Equal(t, tenantB, res.TenantID)
		require.NotEqual(t, owned.ERPUserID, res.ERPUserID, "an account works in one workspace, so the member gets one in Beta")

		var accountTenant, employeeID, fullName string
		var member bool
		require.NoError(t, pool.QueryRow(ctx, `
			SELECT tenant_id::text, COALESCE(employee_id, ''), full_name, linearbits_member FROM workspace_members WHERE id = $1`,
			res.ERPUserID).Scan(&accountTenant, &employeeID, &fullName, &member))
		require.Equal(t, tenantB, accountTenant)
		require.True(t, member)
		require.NotEmpty(t, employeeID, "created as the invitations module creates an invitee: with an employee record")
		require.Equal(t, "Owner Person", fullName)

		require.Equal(t, map[string]string{owned.TenantID: owned.ERPUserID, tenantB: res.ERPUserID}, workspaceAccounts(ctx, t, rt, email))
		openWorkspace(ctx, t, rt, email, owned.TenantID)
		openWorkspace(ctx, t, rt, email, tenantB)

		// Each workspace signs the member in with the role ERP's own sign-in
		// would give that account, and lists it the same: the owner's
		// strongest grant, not whichever grant sorts first.
		roles := map[string]string{}
		list, err := rt.ListWorkspacesForEmail(ctx, email)
		require.NoError(t, err)
		for _, ws := range list {
			roles[ws.TenantID] = ws.Role
		}
		require.Equal(t, map[string]string{owned.TenantID: "tenant_admin", tenantB: "manager"}, roles)
		ownedSession := sessionClaimsIn(t, rt, email, owned.TenantID)
		require.Equal(t, "tenant_admin", ownedSession.Role)
		require.Equal(t, owned.CompanyID, ownedSession.CompanyID, "a request naming no company works where the role landed")
		require.Equal(t, "manager", sessionClaimsIn(t, rt, email, tenantB).Role)

		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: inv})
		require.ErrorIs(t, err, ErrInvitationNotFound, "an accepted invitation cannot be accepted again")

		t.Run("enforces configured owned workspace cap", func(t *testing.T) {
			rt.SetMaxOwnedWorkspaces(1)
			t.Cleanup(func() { rt.SetMaxOwnedWorkspaces(5) })
			_, err := provision(ctx, rt, email, "Gamma Grill")
			var clientErr *ClientError
			require.True(t, errors.As(err, &clientErr), "got %v", err)
			require.Equal(t, http.StatusConflict, clientErr.Status)
		})

		t.Run("an invitation to another company of a joined workspace adds it to the same account", func(t *testing.T) {
			branch := uuid.NewString()
			_, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Beta Branch', 'USD')`, branch, tenantB)
			require.NoError(t, err)
			inv2 := seedInvitation(ctx, t, pool, email, tenantB, branch, "cashier", time.Now().Add(time.Hour))
			require.NotContains(t, sessionCompanyIDs(t, rt, email, tenantB), branch)
			res2, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: inv2})
			require.NoError(t, err)
			require.Equal(t, res.ERPUserID, res2.ERPUserID)
			require.Contains(t, sessionCompanyIDs(t, rt, email, tenantB), branch,
				"the open session sees the joined company at once, not after the cache expires")
			openWorkspace(ctx, t, rt, email, tenantB, branch)
			var role string
			require.NoError(t, pool.QueryRow(ctx, `
				SELECT role_type FROM user_roles WHERE member_id = $1 AND company_id = $2 AND deleted_at IS NULL`,
				res.ERPUserID, branch).Scan(&role))
			require.Equal(t, "cashier", role)

			// The branch's own employee record, which its till and cash need,
			// and the session in the branch carries it, not the first company's.
			var branchEmployee, posRole string
			require.NoError(t, pool.QueryRow(ctx, `
				SELECT id, COALESCE(pos_role, '') FROM employees
				 WHERE user_id = $1 AND company_id = $2 AND deleted_at IS NULL`,
				res.ERPUserID, branch).Scan(&branchEmployee, &posRole))
			require.Equal(t, "cashier", posRole)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/bootstrap/context", nil)
			req.Header.Set("X-Test-Pad-Email", email)
			req.Header.Set("X-Tenant-ID", tenantB)
			req.Header.Set("X-Company-ID", branch)
			cl, err := rt.resolveRequestSessionClaims(req)
			require.NoError(t, err)
			require.Equal(t, branchEmployee, cl.EmployeeID)
			req.Header.Set("X-Company-ID", companyB)
			cl, err = rt.resolveRequestSessionClaims(req)
			require.NoError(t, err)
			require.NotEqual(t, branchEmployee, cl.EmployeeID, "the first company's session keeps its own record")
		})
	})

	t.Run("a new member joins first and can still create a workspace of their own", func(t *testing.T) {
		email := uniqueEmail("newcomer")
		tenantC, companyC := newWorkspace(ctx, t, pool, "Cedar Cafe")
		inv := seedInvitation(ctx, t, pool, email, tenantC, companyC, "cashier", time.Now().Add(time.Hour))
		res, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: inv})
		require.NoError(t, err)

		canCreate, err := rt.CanCreateWorkspaceForProfile(ctx, "", email)
		require.NoError(t, err)
		require.True(t, canCreate)
		owned, err := provision(ctx, rt, email, "Delta Deli")
		require.NoError(t, err, "belonging to Cedar does not stop the member owning a workspace")
		require.NotEqual(t, res.ERPUserID, owned.ERPUserID)
		quota, err := rt.WorkspaceCreationQuotaForProfile(ctx, "", email)
		require.NoError(t, err)
		require.Equal(t, 1, quota.Owned)
		require.True(t, quota.CanCreate, "can still create additional workspaces under cap")
		require.Equal(t, map[string]string{tenantC: res.ERPUserID, owned.TenantID: owned.ERPUserID}, workspaceAccounts(ctx, t, rt, email))
		openWorkspace(ctx, t, rt, email, tenantC)
		openWorkspace(ctx, t, rt, email, owned.TenantID)
	})

	t.Run("refusals", func(t *testing.T) {
		email := uniqueEmail("refused")
		tenantE, companyE := newWorkspace(ctx, t, pool, "Elm Eatery")

		expired := seedInvitation(ctx, t, pool, email, tenantE, companyE, "cashier", time.Now().Add(-time.Minute))
		_, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: expired})
		require.ErrorIs(t, err, ErrInvitationNotFound)

		other := seedInvitation(ctx, t, pool, "someone-else-"+email, tenantE, companyE, "cashier", time.Now().Add(time.Hour))
		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: other})
		require.ErrorIs(t, err, ErrInvitationNotFound, "an invitation to another address")

		tenantS, companyS := newWorkspace(ctx, t, pool, "Sage Shop")
		_, err = pool.Exec(ctx, `
			INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, created_at, updated_at)
			VALUES ($1, $2, $3, 'x', 'Shut Person', 'suspended', now(), now())`, uuid.NewString(), tenantS, email)
		require.NoError(t, err)
		shut := seedInvitation(ctx, t, pool, email, tenantS, companyS, "manager", time.Now().Add(time.Hour))
		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: shut})
		var clientErr *ClientError
		require.True(t, errors.As(err, &clientErr), "got %v", err)
		require.Equal(t, http.StatusForbidden, clientErr.Status, "accepting never reopens a shut account")

		operator := uniqueEmail("operator")
		operatorID := uuid.NewString()
		_, err = pool.Exec(ctx, `
			INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, created_at, updated_at)
			VALUES ($1, NULL, $2, 'x', 'Operator', 'active', now(), now())`, operatorID, operator)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `
			INSERT INTO user_roles (id, member_id, tenant_id, role_type, is_active, status, created_at)
			VALUES ($1, $2, NULL, 'platform_admin', true, 'active', now())`, uuid.NewString(), operatorID)
		require.NoError(t, err)
		opInv := seedInvitation(ctx, t, pool, operator, tenantE, companyE, "manager", time.Now().Add(time.Hour))
		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: operator, InvitationID: opInv})
		require.True(t, errors.As(err, &clientErr), "got %v", err)
		require.Equal(t, http.StatusConflict, clientErr.Status)
	})

	t.Run("a request naming no workspace reaches no workspace account and no operator account", func(t *testing.T) {
		unscoped := func(email string) (string, string) {
			t.Helper()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
			req.Header.Set("X-Test-Pad-Email", email)
			cl, err := rt.resolveRequestSessionClaims(req)
			require.NoError(t, err)
			if cl == nil {
				return "", ""
			}
			return cl.UserID, cl.Role
		}

		// A member whose accounts are all in workspaces: a token without a
		// tenant would be refused for any of them, and none of their roles
		// applies outside its workspace.
		email := uniqueEmail("scoped")
		owned, err := provision(ctx, rt, email, "Hazel Hall")
		require.NoError(t, err)
		require.NotEmpty(t, owned.ERPUserID)
		userID, role := unscoped(email)
		require.Empty(t, userID, "got %s as %s", userID, role)

		// An ERP platform operator's account is reached only through the
		// platform-owner path, never by a member whose email matches it.
		operator := uniqueEmail("operator-unscoped")
		operatorID := uuid.NewString()
		_, err = pool.Exec(ctx, `
			INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, created_at, updated_at)
			VALUES ($1, NULL, $2, 'x', 'Operator', 'active', now(), now())`, operatorID, operator)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `
			INSERT INTO user_roles (id, member_id, tenant_id, role_type, is_active, status, created_at)
			VALUES ($1, $2, NULL, 'platform_admin', true, 'active', now())`, uuid.NewString(), operatorID)
		require.NoError(t, err)
		userID, role = unscoped(operator)
		require.Empty(t, userID, "a non-owner got %s as %s", userID, role)
	})

	t.Run("an email still names one account outside LinearBits", func(t *testing.T) {
		email := uniqueEmail("native")
		tenantF, _ := newWorkspace(ctx, t, pool, "Fig Foods")
		tenantG, _ := newWorkspace(ctx, t, pool, "Grape Goods")
		insert := func(tenantID string, member bool) error {
			_, err := pool.Exec(ctx, `
				INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, linearbits_member, created_at, updated_at)
				VALUES ($1, $2, $3, 'x', 'Native', 'active', $4, now(), now())`, uuid.NewString(), tenantID, email, member)
			return err
		}
		require.NoError(t, insert(tenantF, false))
		require.Error(t, insert(tenantG, false), "two ERP accounts outside LinearBits cannot share an email")
		require.NoError(t, insert(tenantG, true), "a LinearBits member's account in another workspace can")
		require.Error(t, insert(tenantG, true), "one account per workspace")
	})
}
