package service_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/modules/collaboration/service"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// The id reads run on Postgres itself: a fake pool accepts a comparison the
// server refuses (uuid = text), and then no task can be assigned and no
// comment can mention anyone. An id that is not a uuid is nobody, not an error.
func TestMembersAreReadByIDFromPostgres(t *testing.T) {
	ctx := context.Background()
	pool := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := testutil.SeedDefaultFlowTenantAndCompany(ctx, t, pool)
	otherCompanyID := uuid.NewString()
	_, err := pool.Exec(ctx, `INSERT INTO companies (id, tenant_id, name, currency) VALUES ($1, $2, 'Other Integration Company', 'USD')`, otherCompanyID, tenantID)
	require.NoError(t, err, "insert second company in the same tenant")
	t.Cleanup(func() {
		_, err := pool.Exec(ctx, `DELETE FROM companies WHERE id = $1 AND tenant_id = $2`, otherCompanyID, tenantID)
		require.NoError(t, err)
	})

	member := func(name, company, roleType string) string {
		t.Helper()
		id := uuid.NewString()
		_, err := pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, full_name) VALUES ($1, $2, $3, NULLIF($4, ''))`,
			id, tenantID, id+"@members.test", name)
		require.NoError(t, err, "insert member")
		t.Cleanup(func() {
			_, err := pool.Exec(ctx, `DELETE FROM user_roles WHERE member_id = $1::uuid`, id)
			require.NoError(t, err)
			_, err = pool.Exec(ctx, `DELETE FROM workspace_members WHERE id = $1::uuid`, id)
			require.NoError(t, err)
		})
		_, err = pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, member_id, company_id, role_type) VALUES ($1, $2, NULLIF($3, ''), $4)`,
			tenantID, id, company, roleType)
		require.NoError(t, err, "insert role")
		return id
	}
	omar := member("Omar Said", companyID, "sales_rep")
	nadia := member("Nadia Fahmy", "", "admin")
	unnamed := member("", companyID, "sales_rep")
	elsewhere := member("Other Company", otherCompanyID, "sales_rep")
	shopper := member("Portal Customer", companyID, "customer")

	dir := service.NewMemberDirectory(pluginkit.ServiceDeps{DB: pool, Registry: pluginkit.NewServiceRegistry()})
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: omar, Role: "sales_rep"})
	ids := []string{omar, nadia, unnamed, elsewhere, shopper, uuid.NewString(), "not-a-uuid"}

	mentioned, err := dir.Members(scoped, ids)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{omar, nadia}, slices.Collect(maps.Keys(mentioned)))
	require.Equal(t, "Omar Said", mentioned[omar].Name)

	looked, err := dir.Lookup(scoped, service.MemberLookupRequest{IDs: ids})
	require.NoError(t, err)
	require.Equal(t, []service.Member{{ID: nadia, Name: "Nadia Fahmy"}, {ID: omar, Name: "Omar Said"}}, looked.Items)

	assignable, err := dir.AssigneeNames(scoped, ids)
	require.NoError(t, err)
	require.Equal(t, map[string]string{omar: "Omar Said", nadia: "Nadia Fahmy", unnamed: ""}, assignable)

	searched, err := dir.Lookup(scoped, service.MemberLookupRequest{Query: "omar"})
	require.NoError(t, err)
	require.Contains(t, searched.Items, service.Member{ID: omar, Name: "Omar Said"})
}
