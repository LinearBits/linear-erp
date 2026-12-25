//go:build integration

package erp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// An invitation is re-checked against its inviter when a LinearBits member
// accepts it, as the native accept does: an inviter demoted since cannot have
// it grant what they no longer could, and the invitation stays pending.
func TestBridgeAcceptRechecksTheInviter(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)
	tenantID, companyID := newWorkspace(ctx, t, pool, "Inviter Recheck")

	email := uniqueEmail("demoted-inviter")
	inv := seedInvitation(ctx, t, pool, email, tenantID, companyID, "manager", time.Now().Add(time.Hour))
	_, err := pool.Exec(ctx, `
		UPDATE user_roles SET role_type = 'cashier'
		 WHERE member_id = (SELECT invited_by FROM company_invitations WHERE id = $1)`, inv)
	require.NoError(t, err)

	_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: inv})
	var clientErr *ClientError
	require.True(t, errors.As(err, &clientErr), "err = %v", err)
	require.Equal(t, http.StatusForbidden, clientErr.Status)

	var status string
	require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM company_invitations WHERE id = $1`, inv).Scan(&status))
	require.Equal(t, "pending", status)
	var joined bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_members WHERE lower(email) = $1 AND tenant_id = $2)`, email, tenantID).Scan(&joined))
	require.False(t, joined, "a refused accept must not add the member")
}

// A legacy tenant-less account that ProvisionTenant cannot make an owner
// (it still has a default workspace and company) is passed over: the member gets a new
// account for the new workspace instead of a provisioning error forever. A
// legacy member account in the way of a new one is a clear conflict.
func TestProvisionSkipsLegacyAccountsThatCannotOwn(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)
	legacyTenant, legacyCompany := newWorkspace(ctx, t, pool, "Legacy Home")

	legacyAccount := func(email string, member bool, verified *bool) string {
		t.Helper()
		id := uuid.NewString()
		_, err := pool.Exec(ctx, `
			INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, linearbits_member, default_tenant_id, default_company_id, is_verified, created_at, updated_at)
			VALUES ($1, NULL, $2, CASE WHEN $3 THEN NULL ELSE 'x' END, 'Legacy', 'active', $3, $4, $5, $6, now(), now())`,
			id, email, member, legacyTenant, legacyCompany, verified)
		require.NoError(t, err)
		return id
	}

	t.Run("a legacy password account with a default workspace", func(t *testing.T) {
		email := uniqueEmail("legacy-owner")
		legacy := legacyAccount(email, false, nil)
		canCreate, err := rt.CanCreateWorkspaceForProfile(ctx, "", email)
		require.NoError(t, err)
		require.True(t, canCreate)

		res, err := provision(ctx, rt, email, "Fresh Start")
		require.NoError(t, err)
		require.NotEqual(t, legacy, res.ERPUserID, "the legacy account cannot own a workspace")
		var tenantID *string
		require.NoError(t, pool.QueryRow(ctx, `SELECT tenant_id::text FROM workspace_members WHERE id = $1`, legacy).Scan(&tenantID))
		require.Nil(t, tenantID, "the legacy account is left as it was")
	})

	t.Run("an unverified tenant-less account matched by email", func(t *testing.T) {
		email := uniqueEmail("unverified-owner")
		unverified := false
		id := uuid.NewString()
		_, err := pool.Exec(ctx, `
			INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, is_verified, created_at, updated_at)
			VALUES ($1, NULL, $2, 'x', 'Unverified', 'active', $3, now(), now())`, id, email, &unverified)
		require.NoError(t, err)
		res, err := provision(ctx, rt, email, "Proven Owner")
		require.NoError(t, err)
		require.NotEqual(t, id, res.ERPUserID, "an unproven address must not hand its account to the member")
	})

	t.Run("a legacy member account in the way", func(t *testing.T) {
		email := uniqueEmail("legacy-member")
		legacyAccount(email, true, nil)
		canCreate, err := rt.CanCreateWorkspaceForProfile(ctx, "", email)
		require.NoError(t, err)
		require.False(t, canCreate)

		_, err = provision(ctx, rt, email, "Blocked Start")
		var clientErr *ClientError
		require.True(t, errors.As(err, &clientErr), "err = %v", err)
		require.Equal(t, http.StatusConflict, clientErr.Status)
	})
}

// Closing a LinearBits account shuts only that person's ERP accounts (one
// under the same address linked to someone else's profile is not theirs),
// first asks for another workspace admin where they are the only one, and
// frees the address so the person can be invited back later.
func TestDetachPadProfileGuardsOtherProfilesAndFreesTheEmail(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)

	profile := func(email string) string {
		t.Helper()
		id := uuid.NewString()
		_, err := pool.Exec(ctx, `INSERT INTO identity.users (id, email) VALUES ($1, $2)`, id, email)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.users WHERE id = $1`, id) })
		return id
	}
	provisionFor := func(profileID, email, store string) *ProvisionWorkspaceResult {
		t.Helper()
		rate, inclusive := 14.0, true
		res, err := rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
			ProfileID: profileID, Email: email, DisplayName: store, StoreName: store,
			Host:     "closure-" + strings.ToLower(uuid.NewString()[:8]),
			Currency: "USD", Timezone: "UTC", Country: "Egypt",
			SalesTaxRate: &rate, PricesIncludeTax: &inclusive, OwnerPOSPIN: "1234",
		})
		require.NoError(t, err)
		return res
	}

	email := uniqueEmail("closing")
	closing := profile(email)
	owned := provisionFor(closing, email, "Closing Owner Shop")
	other := profile(uniqueEmail("successor"))
	others := provisionFor(other, email, "Same Address Shop")
	require.NotEqual(t, owned.ERPUserID, others.ERPUserID)

	// Alone in the workspace: closing orphans nobody.
	names, err := rt.WorkspacesLeftWithoutAdmin(ctx, closing, email)
	require.NoError(t, err)
	require.Empty(t, names)

	colleague := uuid.NewString()
	_, err = pool.Exec(ctx, `
		INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status, created_at, updated_at)
		VALUES ($1, $2, $3, 'x', 'Colleague', 'active', now(), now())`,
		colleague, owned.TenantID, uniqueEmail("colleague"))
	require.NoError(t, err)
	names, err = rt.WorkspacesLeftWithoutAdmin(ctx, closing, email)
	require.NoError(t, err)
	require.Equal(t, []string{"Closing Owner Shop"}, names, "the colleague would be left with no admin")

	_, err = pool.Exec(ctx, `
		INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, base_role_type, is_active, status, assigned_date, created_at, updated_at)
		VALUES ($1, $2, $3::uuid, NULL, 'tenant_admin', 'tenant_admin', true, 'active', now(), now(), now())`,
		uuid.NewString(), colleague, owned.TenantID)
	require.NoError(t, err)
	names, err = rt.WorkspacesLeftWithoutAdmin(ctx, closing, email)
	require.NoError(t, err)
	require.Empty(t, names, "another workspace admin takes over")

	require.NoError(t, rt.DetachPadProfile(ctx, closing, email))
	var closedGone, otherLive bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT deleted_at IS NOT NULL AND status = 'deactivated' AND user_id IS NULL FROM workspace_members WHERE id = $1`, owned.ERPUserID).Scan(&closedGone))
	require.True(t, closedGone, "the closing member's account is shut")
	require.NoError(t, pool.QueryRow(ctx, `SELECT deleted_at IS NULL AND status = 'active' AND user_id = $2 FROM workspace_members WHERE id = $1`, others.ERPUserID, other).Scan(&otherLive))
	require.True(t, otherLive, "an account under the same address linked to another profile is not the closing member's")
	var linkedEmployees, tillCredentials int
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE user_id IS NOT NULL), count(*) FILTER (WHERE pos_pin_hash IS NOT NULL OR badge_id IS NOT NULL)
		  FROM employees WHERE tenant_id = $1::uuid AND lower(email) = $2`, owned.TenantID, email).Scan(&linkedEmployees, &tillCredentials))
	require.Zero(t, linkedEmployees, "the closed account's employee record is freed")
	require.Zero(t, tillCredentials, "a freed employee record keeps no till PIN or badge")

	// The address is free again: the person is invited back on a new account.
	_, err = pool.Exec(ctx, `UPDATE identity.users SET email = 'erased-' || id || '@example.invalid' WHERE id = $1`, closing)
	require.NoError(t, err, "closure anonymizes the profile")
	returning := profile(email)
	inv := seedInvitation(ctx, t, pool, email, owned.TenantID, owned.CompanyID, "cashier", time.Now().Add(time.Hour))
	joined, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: returning, Email: email, InvitationID: inv})
	require.NoError(t, err)
	require.NotEqual(t, owned.ERPUserID, joined.ERPUserID)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM employees WHERE tenant_id = $1::uuid AND user_id = $2`, owned.TenantID, joined.ERPUserID).Scan(&linkedEmployees))
	require.Equal(t, 1, linkedEmployees, "the returning person's account takes their employee record back")
}
