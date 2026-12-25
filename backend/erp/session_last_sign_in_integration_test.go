//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A member who signs in to LinearBits never signs in to the ERP itself: the
// access review and My profile read when they last did from what is kept here.
func TestOpeningAWorkspaceKeepsWhenTheMemberSignedIn(t *testing.T) {
	ctx := context.Background()
	rt, pool := openIntegrationRuntime(ctx, t)
	email := uniqueEmail("last-sign-in")
	ws, err := provision(ctx, rt, email, "Sign-in Store")
	require.NoError(t, err)
	c := signInCaller{t: t, rt: rt, tenantID: ws.TenantID, companyID: ws.CompanyID}
	open := func(ago time.Duration) {
		t.Helper()
		rt.InvalidateSessionForEmail(email)
		code, out := c.opens(signedIn{email: email, method: "google", ago: ago})
		require.Equal(t, http.StatusOK, code, "%v", out)
	}
	kept := func(want time.Duration) {
		t.Helper()
		var at *time.Time
		require.NoError(t, pool.QueryRow(ctx, `SELECT last_login_at FROM workspace_members WHERE tenant_id = $1 AND email = $2`, ws.TenantID, email).Scan(&at))
		require.NotNil(t, at)
		require.WithinDuration(t, time.Now().Add(-want), *at, 5*time.Second)
	}

	open(48 * time.Hour)
	kept(48 * time.Hour)
	open(time.Hour)
	kept(time.Hour)
	// An older session still open on another device changes nothing.
	open(48 * time.Hour)
	kept(time.Hour)
}
