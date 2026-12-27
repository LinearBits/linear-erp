//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Two people who edit one custom role do not undo each other's work.
func TestCustomRoleSaveRefusesAnOlderCopy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Two Editors")
	role := shop.customRole("Night shift", "cashier", "customer:view")
	opened := func() map[string]any {
		_, body := shop.fn(shop.owner, "getCustomRolePermissions", map[string]any{"role_id": role})
		version := deepString(body, "updated_at")
		require.NotEmpty(t, version, "%+v", body)
		return map[string]any{"updated_at": version}
	}
	first, second := opened(), opened()
	code, body := shop.setRole(shop.owner, role, first, "customer:view", "product:view")
	require.Equal(t, http.StatusOK, code, "%+v", body)

	code, body = shop.setRole(shop.owner, role, second, "customer:view", "customer:delete")
	require.Equal(t, http.StatusPreconditionFailed, code, "%+v", body)
	_, body = shop.fn(shop.owner, "getCustomRolePermissions", map[string]any{"role_id": role})
	kept := asJSON(t, body["data"].(map[string]any)["permissions"])
	require.Contains(t, kept, `"product"`)
	require.NotContains(t, kept, `"delete"`)

	code, body = shop.setRole(shop.owner, role, opened(), "customer:view", "customer:delete")
	require.Equal(t, http.StatusOK, code, "%+v", body)
	code, body = shop.setRole(shop.owner, role, nil, "customer:view")
	require.Equal(t, http.StatusOK, code, "a caller that names no version: %+v", body)
}
