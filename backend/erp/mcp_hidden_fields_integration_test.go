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

	"github.com/LinearBits/linear-bits/shared/erpcontract"
)

// linkProfile ties a workspace account to a LinearBits profile, as the MCP
// bridge finds it.
func (s *rolesShop) linkProfile(userID string) string {
	s.t.Helper()
	profileID := uuid.NewString()
	_, err := s.pool.Exec(s.ctx, `INSERT INTO identity.users (id) VALUES ($1::uuid)`, profileID)
	require.NoError(s.t, err)
	_, err = s.pool.Exec(s.ctx, `UPDATE workspace_members SET user_id = $2::uuid WHERE id = $1`, userID, profileID)
	require.NoError(s.t, err)
	return profileID
}

func requireClientStatus(t *testing.T, status int, err error) {
	t.Helper()
	var refused *erpcontract.ClientError
	require.True(t, errors.As(err, &refused), "want a %d refusal, got %v", status, err)
	require.Equal(t, status, refused.Status, refused.Message)
}

// Which rows a filter returns, and the order a sort puts them in, say what a
// field holds as well as reading it does.
func TestMCPListDoesNotFilterOrSortByAHiddenField(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "MCP Hidden")
	code, body := shop.fn(shop.owner, "saveCustomField", map[string]any{"entity": "Product", "label": "Margin", "type": "text"})
	require.Equal(t, http.StatusOK, code, "%+v", body)
	margin := "custom_fields." + deepString(body, "key")
	email, userID := shop.person("clerk")
	profileID := shop.linkProfile(userID)
	shop.give(userID, "manager", map[string]any{"role_id": shop.roleWith(map[string]any{
		"field_rules": []map[string]any{
			{"resource": "product", "field": margin, "access": "hidden"},
			{"resource": "product", "field": "name", "access": "hidden"},
		},
	}, "No margins", "manager", "product:view")})

	list := func(filters map[string]any, sort string) error {
		_, err := rt.ListWorkspaceRecords(ctx, profileID, email, erpcontract.ERPEntityListParams{
			TenantID: shop.tenantID, CompanyID: shop.companyID, Entity: "Product", Filters: filters, Sort: sort,
		})
		return err
	}
	require.NoError(t, list(map[string]any{"status": "active"}, "-created_at"))
	for name, err := range map[string]error{
		"own field": list(map[string]any{margin: "40"}, ""),
		"JSON copy": list(map[string]any{"raw_payload->>'name'": "Milk"}, "-created_at"),
		"sort":      list(nil, "name"),
	} {
		t.Run(name, func(t *testing.T) { requireClientStatus(t, http.StatusForbidden, err) })
	}
}
