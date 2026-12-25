//go:build integration

package erp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// An account an administrator made from the People page belongs to nobody on
// LinearBits until the person with that email opens the workspace: from then on
// it is linked to their profile. Moving the account to another email unlinks it.
func TestOpeningAWorkspaceLinksTheAccountToTheProfile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)
	tenantID, companyID := newWorkspace(ctx, t, pool, "Willow Works")

	newProfile := func(email string) string {
		id := uuid.NewString()
		_, err := pool.Exec(ctx, `INSERT INTO identity.users (id, email) VALUES ($1, $2)`, id, email)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.users WHERE id = $1`, id) })
		return id
	}
	newAccount := func(email string) string {
		id := uuid.NewString()
		_, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, default_tenant_id, default_company_id, created_at, updated_at)
			VALUES ($1, $2, $3, 'x', 'Added by hand', 'active', $2, $4, now(), now())`, id, tenantID, email, companyID)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_active, is_default, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 'cashier', true, true, now(), now())`, uuid.NewString(), id, tenantID, companyID)
		require.NoError(t, err)
		return id
	}
	open := func(email, profileID string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/entities/Customer", nil)
		req.Header.Set("X-Tenant-ID", tenantID)
		req.Header.Set("X-Company-ID", companyID)
		req.Header.Set("X-Test-Pad-Email", email)
		req.Header.Set("X-Test-Pad-Profile", profileID)
		cl, err := rt.resolveRequestSessionClaims(req)
		require.NoError(t, err)
		require.NotNil(t, cl)
	}
	linked := func(userID string) string {
		var id string
		require.NoError(t, pool.QueryRow(ctx, `SELECT COALESCE(user_id::text, '') FROM workspace_members WHERE id = $1`, userID).Scan(&id))
		return id
	}

	email := uniqueEmail("by-hand")
	userID, profileID := newAccount(email), newProfile(email)
	require.Empty(t, linked(userID))
	open(email, profileID)
	require.Equal(t, profileID, linked(userID))

	// Another account of the workspace is never linked to the same person.
	other := newAccount(uniqueEmail("second"))
	rt.linkProfile(ctx, other, profileID, email)
	require.Empty(t, linked(other))

	repo := authrepo.NewUserRepository(pool)
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	account, err := repo.FindByID(scoped, userID)
	require.NoError(t, err)
	account.FullName = "Renamed"
	require.NoError(t, repo.Update(scoped, account))
	require.Equal(t, profileID, linked(userID), "another edit keeps the link")
	account.Email = uniqueEmail("moved")
	require.NoError(t, repo.Update(scoped, account))
	require.Empty(t, linked(userID), "the account moved to another person")
}
