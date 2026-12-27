//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

func (s *rolesShop) setModule(companyID, code string, on bool) {
	s.t.Helper()
	_, err := s.pool.Exec(s.ctx, `
		INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, subscription_type, raw_payload)
		SELECT $1, $2::uuid, NULLIF($3, ''), m.id, m.code, $5, 'active', 'included', '{}' FROM modules m WHERE m.code = $4`,
		uuid.NewString(), s.tenantID, companyID, code, on)
	require.NoError(s.t, err)
}

// An app one company turned off is off for its records over MCP too, and an
// app only that company turned on is on.
func TestMCPFollowsACompanysOwnApps(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "MCP Apps")
	other := shop.secondCompany()
	var ownerID string
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM workspace_members WHERE tenant_id = $1::uuid AND email = $2`, shop.tenantID, shop.owner).Scan(&ownerID))
	profileID := shop.linkProfile(ownerID)
	_, err := pool.Exec(ctx, `DELETE FROM tenant_modules WHERE tenant_id = $1::uuid AND module_code IN ('tickets', 'training')`, shop.tenantID)
	require.NoError(t, err)
	shop.setModule("", "tickets", true)
	shop.setModule(other, "tickets", false)
	shop.setModule("", "training", false)
	shop.setModule(other, "training", true)

	list := func(companyID, entity string) error {
		_, err := rt.ListWorkspaceRecords(ctx, profileID, shop.owner, erpcontract.ERPEntityListParams{TenantID: shop.tenantID, CompanyID: companyID, Entity: entity})
		return err
	}
	listed := func(companyID, entity string) bool {
		entities, err := rt.ListWorkspaceEntities(ctx, profileID, shop.owner, shop.tenantID, companyID)
		require.NoError(t, err)
		for _, e := range entities {
			if e.Entity == entity {
				return true
			}
		}
		return false
	}
	require.NoError(t, list(shop.companyID, "Ticket"))
	require.True(t, listed(shop.companyID, "Ticket"))
	requireClientStatus(t, http.StatusForbidden, list(other, "Ticket"))
	require.False(t, listed(other, "Ticket"))
	requireClientStatus(t, http.StatusForbidden, list(shop.companyID, "TrainingCourse"))
	require.NoError(t, list(other, "TrainingCourse"))

	subject := "Findme" + uuid.NewString()[:8]
	for _, companyID := range []string{shop.companyID, other} {
		shop.insert("tickets", map[string]any{"company_id": companyID, "subject": subject, "reference": uuid.NewString()[:8], "status": "open", "priority": "medium"})
	}
	hits, err := rt.SearchWorkspaceEntities(ctx, profileID, shop.owner, shop.tenantID, subject, 10)
	require.NoError(t, err)
	var companies []string
	for _, hit := range hits {
		if hit.Kind == "erp_ticket" {
			companies = append(companies, hit.CompanyID)
		}
	}
	require.Equal(t, []string{shop.companyID}, companies)
}
