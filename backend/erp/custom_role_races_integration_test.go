//go:build integration

package erp

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// whileBlocked runs call beside the open transaction tx, lets finish end tx
// once call waits for it, and returns the answer of call.
func (s *rolesShop) whileBlocked(tx pgx.Tx, call func() (int, map[string]any), finish func()) (int, map[string]any) {
	s.t.Helper()
	var pid int
	require.NoError(s.t, tx.QueryRow(s.ctx, `SELECT pg_backend_pid()`).Scan(&pid))
	type answer struct {
		code int
		body map[string]any
	}
	done := make(chan answer, 1)
	go func() {
		code, body := call()
		done <- answer{code, body}
	}()
	require.Eventually(s.t, func() bool {
		var waiting bool
		err := s.pool.QueryRow(s.ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, pid).Scan(&waiting)
		return err == nil && (waiting || len(done) > 0)
	}, 10*time.Second, 10*time.Millisecond)
	finish()
	got := <-done
	return got.code, got.body
}

// A person never ends up with a role that is deleted at that moment: it would
// leave them the whole built-in role underneath.
func TestCustomRoleIsNotGivenWhileItIsDeleted(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rt, pool := openRolesRuntime(ctx, t)
	shop := openRolesShop(ctx, t, rt, pool, "Role Races")
	begin := func() pgx.Tx {
		tx, err := pool.Begin(ctx)
		require.NoError(t, err)
		t.Cleanup(func() { _ = tx.Rollback(context.WithoutCancel(ctx)) })
		_, err = tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, shop.tenantID)
		require.NoError(t, err)
		return tx
	}
	run := func(tx pgx.Tx, sql string, args ...any) {
		t.Helper()
		tag, err := tx.Exec(ctx, sql, args...)
		require.NoError(t, err)
		require.EqualValues(t, 1, tag.RowsAffected())
	}

	t.Run("deleted while it is being given", func(t *testing.T) {
		role := shop.customRole("Given", "cashier", "sale:view")
		_, someone := shop.person("given")
		tx := begin()
		run(tx, `INSERT INTO user_roles (id, tenant_id, company_id, member_id, role_id, role_type, is_active, status)
			VALUES ($1, $2, $3, $4, $5, 'cashier', true, 'active')`, uuid.NewString(), shop.tenantID, shop.companyID, someone, role)
		code, body := shop.whileBlocked(tx, func() (int, map[string]any) {
			return shop.fn(shop.owner, "deleteCustomRole", map[string]any{"role_id": role})
		}, func() { require.NoError(t, tx.Commit(ctx)) })
		require.Equal(t, http.StatusConflict, code, "%+v", body)
	})

	t.Run("given while it is being deleted", func(t *testing.T) {
		role := shop.customRole("Deleted", "cashier", "sale:view")
		_, someone := shop.person("deleted")
		tx := begin()
		run(tx, `UPDATE roles SET archived = true, is_active = false WHERE id = $1`, role)
		code, body := shop.whileBlocked(tx, func() (int, map[string]any) {
			return shop.fn(shop.owner, "assignUserRole", map[string]any{
				"user_id": someone, "role_type": "cashier", "role_id": role, "company_id": shop.companyID, "scope": "company",
			})
		}, func() { require.NoError(t, tx.Commit(ctx)) })
		require.Equal(t, http.StatusNotFound, code, "%+v", body)
	})
}
