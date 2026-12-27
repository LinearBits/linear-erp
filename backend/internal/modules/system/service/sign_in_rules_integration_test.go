//go:build integration

package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/tenant/erpsecurity"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Two owners, each on another server, change different rules: the second save
// keeps the first one's although its server still remembers the rules before it.
func TestSignInRuleSavesKeepEachOther(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	admin := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, admin, tenantID, uuid.NewString(), "two owners", "Shop")
	owner := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: uuid.NewString(), Role: "tenant_admin"})

	servers := make([]signInRules, 2)
	for i := range servers {
		store := erpsecurity.NewStore(testutil.OpenIntegrationRLSDBPool(t, ctx))
		store.UseHostSignIn(func() []string { return []string{"password", "google"} })
		servers[i] = signInRules{store: store}
	}
	eight := 8
	_, err := servers[0].update(owner, updateSignInRulesRequest{MaxSessionHours: &eight})
	require.NoError(t, err)
	_, err = servers[1].get(owner, struct{}{})
	require.NoError(t, err)

	four := 4
	_, err = servers[0].update(owner, updateSignInRulesRequest{MaxSessionHours: &four})
	require.NoError(t, err)
	everyMethod := []string{}
	saved, err := servers[1].update(owner, updateSignInRulesRequest{AllowedMethods: &everyMethod})
	require.NoError(t, err)
	require.Equal(t, 4, saved.MaxSessionHours)

	var hours int
	require.NoError(t, admin.QueryRow(ctx, `SELECT max_session_hours FROM tenant_erp_security WHERE tenant_id = $1`, tenantID).Scan(&hours))
	require.Equal(t, 4, hours)
}
