//go:build integration

package erp

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// An invitation is accepted onto the member's own account in the workspace:
// the one linked to their LinearBits profile, even after they changed email,
// and never an account another LinearBits member is linked to.
func TestAcceptInvitationFollowsTheMembersProfile(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)
	tenantID, companyID := newWorkspace(ctx, t, pool, "Juniper Joinery")
	branch := uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Juniper Branch', 'USD')`, branch, tenantID)
	require.NoError(t, err)

	profile := func(email string) string {
		t.Helper()
		id := uuid.NewString()
		_, err := pool.Exec(ctx, `INSERT INTO identity.users (id, email) VALUES ($1, $2)`, id, email)
		require.NoError(t, err)
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.users WHERE id = $1`, id) })
		return id
	}

	t.Run("a member who changed email joins another company on the same account", func(t *testing.T) {
		oldEmail, newEmail := uniqueEmail("moved"), uniqueEmail("moved-new")
		profileID := profile(newEmail)
		first := seedInvitation(ctx, t, pool, oldEmail, tenantID, companyID, "cashier", time.Now().Add(time.Hour))
		joined, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: profileID, Email: oldEmail, InvitationID: first})
		require.NoError(t, err)

		second := seedInvitation(ctx, t, pool, newEmail, tenantID, branch, "manager", time.Now().Add(time.Hour))
		res, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: profileID, Email: newEmail, InvitationID: second})
		require.NoError(t, err)
		require.Equal(t, joined.ERPUserID, res.ERPUserID, "no second account in the workspace for the same member")
		var accounts int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM workspace_members WHERE tenant_id = $1 AND user_id = $2`, tenantID, profileID).Scan(&accounts))
		require.Equal(t, 1, accounts)
	})

	t.Run("an email whose account another member is linked to grants them nothing", func(t *testing.T) {
		email := uniqueEmail("reused")
		first := seedInvitation(ctx, t, pool, email, tenantID, companyID, "cashier", time.Now().Add(time.Hour))
		_, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: profile(uniqueEmail("earlier-owner")), Email: email, InvitationID: first})
		require.NoError(t, err)

		second := seedInvitation(ctx, t, pool, email, tenantID, branch, "manager", time.Now().Add(time.Hour))
		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: profile(email), Email: email, InvitationID: second})
		var clientErr *ClientError
		require.True(t, errors.As(err, &clientErr), "got %v", err)
		require.Equal(t, http.StatusConflict, clientErr.Status)
		var status string
		require.NoError(t, pool.QueryRow(ctx, `SELECT status FROM company_invitations WHERE id = $1`, second).Scan(&status))
		require.Equal(t, "pending", status)
	})

	t.Run("a second invitation does not replace a member's role", func(t *testing.T) {
		email := uniqueEmail("already-member")
		profileID := profile(email)
		first := seedInvitation(ctx, t, pool, email, tenantID, companyID, "manager", time.Now().Add(time.Hour))
		joined, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: profileID, Email: email, InvitationID: first})
		require.NoError(t, err)

		second := seedInvitation(ctx, t, pool, email, tenantID, companyID, "viewer", time.Now().Add(time.Hour))
		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: profileID, Email: email, InvitationID: second})
		var clientErr *ClientError
		require.True(t, errors.As(err, &clientErr), "got %v", err)
		require.Equal(t, http.StatusConflict, clientErr.Status)
		var role string
		require.NoError(t, pool.QueryRow(ctx, `SELECT role_type FROM user_roles WHERE member_id = $1 AND company_id = $2 AND deleted_at IS NULL`,
			joined.ERPUserID, companyID).Scan(&role))
		require.Equal(t, "manager", role)
	})

	t.Run("a profile edit renames only its own accounts", func(t *testing.T) {
		email := uniqueEmail("renamed")
		owner := profile(uniqueEmail("account-owner"))
		inv := seedInvitation(ctx, t, pool, email, tenantID, companyID, "cashier", time.Now().Add(time.Hour))
		res, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{ProfileID: owner, Email: email, DisplayName: "Account Owner", InvitationID: inv})
		require.NoError(t, err)

		rt.SyncPadProfile(ctx, profile(email), email, "Someone Else")
		var name, linked string
		require.NoError(t, pool.QueryRow(ctx, `SELECT full_name, user_id::text FROM workspace_members WHERE id = $1`, res.ERPUserID).Scan(&name, &linked))
		require.Equal(t, "Account Owner", name)
		require.Equal(t, owner, linked)
	})

	t.Run("an archived workspace's invitation is not accepted", func(t *testing.T) {
		archivedTenant, archivedCompany := newWorkspace(ctx, t, pool, "Archived Acres")
		email := uniqueEmail("archived")
		inv := seedInvitation(ctx, t, pool, email, archivedTenant, archivedCompany, "cashier", time.Now().Add(time.Hour))
		_, err := pool.Exec(ctx, `UPDATE tenants SET archived = true WHERE id = $1`, archivedTenant)
		require.NoError(t, err)
		_, err = rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: inv})
		require.ErrorIs(t, err, ErrInvitationNotFound)
	})
}
