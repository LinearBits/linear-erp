//go:build integration

package erp

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-bits/shared/erpcontract"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
)

// TestWorkspaceLifecycle takes one shop through its whole life next to another
// one: a copy, a deletion, a restore, a second deletion and the erasure.
func TestWorkspaceLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	t.Setenv("FILE_UPLOAD_DIR", t.TempDir())
	rt, pool := openIntegrationRuntime(ctx, t)

	owner, neighbour, manager := uniqueEmail("owner"), uniqueEmail("neighbour"), uniqueEmail("manager")
	shop, err := provision(ctx, rt, owner, "Corner Shop")
	require.NoError(t, err)
	other, err := provision(ctx, rt, neighbour, "Next Door")
	require.NoError(t, err)
	managerID := uuid.NewString()
	_, err = pool.Exec(ctx, `INSERT INTO workspace_members (id, tenant_id, email, password_hash, full_name, status) VALUES ($1, $2, $3, 'x', 'Manager', 'active')`,
		managerID, shop.TenantID, manager)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `INSERT INTO user_roles (id, member_id, tenant_id, company_id, role_type, is_default, is_active, status, assigned_date)
		VALUES ($1, $2, $3::uuid, $4, 'company_admin', true, true, 'active', now())`, uuid.NewString(), managerID, shop.TenantID, shop.CompanyID)
	require.NoError(t, err)
	for tenantID, companyID := range map[string]string{shop.TenantID: shop.CompanyID, other.TenantID: other.CompanyID} {
		_, err := pool.Exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name, email) VALUES ($1, $2, $3, $4, 'customer@example.test')`,
			uuid.NewString(), tenantID, companyID, "Customer of "+tenantID)
		require.NoError(t, err)
	}
	call := func(email, tenantID, companyID, name string, body any) (int, map[string]any) {
		t.Helper()
		code, answer := erpCall(t, rt, http.MethodPost, "/api/v1/functions/"+name, email, tenantID, companyID, body)
		if data, ok := answer["data"].(map[string]any); ok {
			return code, data
		}
		return code, answer
	}
	background := workspacedata.New(rt.app.Config(), rt.app.DBPool(), typedrepo.NewTxManager(rt.app.DBPool()))

	t.Run("only the owner gets a copy of the workspace", func(t *testing.T) {
		code, body := call(manager, shop.TenantID, shop.CompanyID, "requestWorkspaceExport", map[string]any{})
		require.Equal(t, http.StatusForbidden, code, "%v", body)
		code, body = call(manager, shop.TenantID, shop.CompanyID, "listWorkspaceExports", map[string]any{})
		require.Equal(t, http.StatusForbidden, code, "%v", body)

		code, body = call(owner, shop.TenantID, shop.CompanyID, "requestWorkspaceExport", map[string]any{})
		require.Equal(t, http.StatusOK, code, "%v", body)
		exportID, _ := body["id"].(string)
		require.NotEmpty(t, exportID, "%v", body)
		require.Equal(t, "queued", body["status"])
		code, body = call(owner, shop.TenantID, shop.CompanyID, "getWorkspaceExportLink", map[string]any{"id": exportID})
		require.Equal(t, http.StatusConflict, code, "a link for a copy that is not made yet: %v", body)

		require.NoError(t, background.RunExports(ctx))
		_, body = call(owner, shop.TenantID, shop.CompanyID, "listWorkspaceExports", map[string]any{})
		require.Equal(t, "ready", body["exports"].([]any)[0].(map[string]any)["status"], "%v", body)
		code, body = call(owner, shop.TenantID, shop.CompanyID, "getWorkspaceExportLink", map[string]any{"id": exportID})
		require.Equal(t, http.StatusOK, code, "%v", body)
		link, _ := body["url"].(string)
		require.True(t, strings.HasPrefix(link, "/api/v1/public/system/workspace-exports/"), link)
		code, body = call(neighbour, other.TenantID, other.CompanyID, "getWorkspaceExportLink", map[string]any{"id": exportID})
		require.Equal(t, http.StatusConflict, code, "another workspace's copy: %v", body)
		_, body = call(neighbour, other.TenantID, other.CompanyID, "listWorkspaceExports", map[string]any{})
		require.Empty(t, body["exports"])

		get := func(path string) *httptest.ResponseRecorder {
			rec := httptest.NewRecorder()
			rt.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			return rec
		}
		require.Equal(t, http.StatusForbidden, get(link[:len(link)-4]+"0000").Code, "a changed signature")
		rec := get(link)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Equal(t, "application/zip", rec.Header().Get("Content-Type"))
		require.Contains(t, rec.Header().Get("Content-Disposition"), "attachment")
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		archive, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		require.NoError(t, err)
		customers := zipText(t, archive, "data/customers.csv")
		require.Contains(t, customers, "Customer of "+shop.TenantID)
		require.NotContains(t, customers, other.TenantID)
		var manifest map[string]any
		require.NoError(t, json.Unmarshal([]byte(zipText(t, archive, "manifest.json")), &manifest))
	})

	t.Run("the owner deletes it and brings it back", func(t *testing.T) {
		profile := uuid.NewString()
		deleted, err := rt.DeletedWorkspacesForProfile(ctx, profile, owner)
		require.NoError(t, err)
		require.Empty(t, deleted)
		code, body := call(manager, shop.TenantID, shop.CompanyID, "deleteTenantWorkspace", map[string]any{"confirmation_name": "Corner Shop"})
		require.Equal(t, http.StatusForbidden, code, "%v", body)
		code, body = call(owner, shop.TenantID, shop.CompanyID, "deleteTenantWorkspace", map[string]any{"confirmation_name": "Corner"})
		require.Equal(t, http.StatusBadRequest, code, "%v", body)
		openWorkspace(ctx, t, rt, owner, shop.TenantID)

		code, body = call(owner, shop.TenantID, shop.CompanyID, "deleteTenantWorkspace", map[string]any{"confirmation_name": "Corner Shop"})
		require.Equal(t, http.StatusOK, code, "%v", body)
		until, err := time.Parse(time.RFC3339, body["restore_until"].(string))
		require.NoError(t, err)
		require.WithinDuration(t, time.Now().AddDate(0, 0, 30), until, time.Hour)
		for _, email := range []string{owner, manager} {
			code, _ = call(email, shop.TenantID, shop.CompanyID, "listWorkspaceExports", map[string]any{})
			require.GreaterOrEqual(t, code, 400, "%s still works in a deleted workspace", email)
		}

		deleted, err = rt.DeletedWorkspacesForProfile(ctx, profile, owner)
		require.NoError(t, err)
		require.Len(t, deleted, 1)
		require.Equal(t, shop.TenantID, deleted[0].TenantID)
		require.Equal(t, "Corner Shop", deleted[0].TenantName)
		for _, email := range []string{manager, neighbour} {
			list, err := rt.DeletedWorkspacesForProfile(ctx, uuid.NewString(), email)
			require.NoError(t, err)
			require.Empty(t, list, email)
			_, err = rt.RestoreWorkspaceForProfile(ctx, uuid.NewString(), email, shop.TenantID)
			require.ErrorIs(t, err, erpcontract.ErrDeletedWorkspaceNotFound, email)
		}
		_, err = rt.RestoreWorkspaceForProfile(ctx, profile, owner, other.TenantID)
		require.ErrorIs(t, err, erpcontract.ErrDeletedWorkspaceNotFound, "a workspace that is open")

		var wg sync.WaitGroup
		results := make([]error, 2)
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, results[i] = rt.RestoreWorkspaceForProfile(ctx, profile, owner, shop.TenantID)
			}()
		}
		wg.Wait()
		restored := 0
		for _, err := range results {
			if err == nil {
				restored++
				continue
			}
			require.ErrorIs(t, err, erpcontract.ErrDeletedWorkspaceNotFound)
		}
		require.Equal(t, 1, restored, "two restores at once")
		for _, email := range []string{owner, manager} {
			openWorkspace(ctx, t, rt, email, shop.TenantID)
		}
		require.Equal(t, 1, customersOf(ctx, t, pool, shop.TenantID))
	})

	t.Run("it is erased only by a server that was told to, after the whole time", func(t *testing.T) {
		code, body := call(owner, shop.TenantID, shop.CompanyID, "deleteTenantWorkspace", map[string]any{"confirmation_name": "Corner Shop"})
		require.Equal(t, http.StatusOK, code, "%v", body)
		cfg := rt.app.Config()
		cfg.WorkspaceErasureEnabled = true
		eraser := workspacedata.New(cfg, rt.app.DBPool(), typedrepo.NewTxManager(rt.app.DBPool()))

		require.NoError(t, eraser.RunErasure(ctx))
		require.Equal(t, 1, customersOf(ctx, t, pool, shop.TenantID), "erased before its time")
		_, err := pool.Exec(ctx, `UPDATE workspace_deletions SET deleted_at = now() - interval '31 days', erase_after = now() - interval '1 day'
			WHERE tenant_id = $1 AND status = 'deleted'`, shop.TenantID)
		require.NoError(t, err)
		require.NoError(t, background.RunErasure(ctx))
		require.Equal(t, 1, customersOf(ctx, t, pool, shop.TenantID), "erased by a server that was not told to")
		_, err = rt.RestoreWorkspaceForProfile(ctx, uuid.NewString(), owner, shop.TenantID)
		require.ErrorIs(t, err, erpcontract.ErrDeletedWorkspaceNotFound, "an owner's restore after the time")

		require.NoError(t, eraser.RunErasure(ctx))
		require.Zero(t, customersOf(ctx, t, pool, shop.TenantID))
		var name, status string
		require.NoError(t, pool.QueryRow(ctx, `SELECT t.name, d.status FROM tenants t JOIN workspace_deletions d ON d.tenant_id = t.id
			WHERE t.id = $1 ORDER BY d.created_at DESC LIMIT 1`, shop.TenantID).Scan(&name, &status))
		require.Equal(t, "Erased workspace", name)
		require.Equal(t, "erased", status)

		require.Equal(t, 1, customersOf(ctx, t, pool, other.TenantID), "the neighbour lost records")
		openWorkspace(ctx, t, rt, neighbour, other.TenantID)
		code, body = call(neighbour, other.TenantID, other.CompanyID, "requestWorkspaceExport", map[string]any{})
		require.Equal(t, http.StatusOK, code, "%v", body)
	})
}

// The operator's side: an operator restores past the owner's date, and a hold
// keeps the data of a workspace whose time is over.
func TestWorkspaceErasureHold(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	t.Setenv("FILE_UPLOAD_DIR", t.TempDir())
	rt, pool := openIntegrationRuntime(ctx, t)
	email := uniqueEmail("held")
	shop, err := provision(ctx, rt, email, "Held Shop")
	require.NoError(t, err)
	cfg := rt.app.Config()
	cfg.WorkspaceErasureEnabled = true
	workspaces := workspacedata.New(cfg, rt.app.DBPool(), typedrepo.NewTxManager(rt.app.DBPool()))
	_, _, err = workspaces.Delete(tenant.BypassContext(ctx), shop.TenantID, "Held Shop", "")
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `UPDATE workspace_deletions SET deleted_at = now() - interval '31 days', erase_after = now() - interval '1 day'
		WHERE tenant_id = $1`, shop.TenantID)
	require.NoError(t, err)
	contents, err := workspaces.Preview(ctx, shop.TenantID)
	require.NoError(t, err)
	require.EqualValues(t, 1, contents.Rows["companies"])
	require.Greater(t, contents.Total, int64(5))
	require.Error(t, workspaces.Hold(ctx, shop.TenantID, "", true, " "), "a hold without a reason")
	require.NoError(t, workspaces.Hold(ctx, shop.TenantID, "", true, "Court order"))
	require.NoError(t, workspaces.RunErasure(ctx))
	var name string
	require.NoError(t, pool.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, shop.TenantID).Scan(&name))
	require.Equal(t, "Held Shop", name)
	_, err = workspaces.Restore(ctx, shop.TenantID, "", false)
	require.NoError(t, err, "an operator's restore after the owner's time")
	workspacedata.ApplyToSessions(ctx, shop.TenantID, false)
	openWorkspace(ctx, t, rt, email, shop.TenantID)
	require.NoError(t, workspaces.RunErasure(ctx))
	openWorkspace(ctx, t, rt, email, shop.TenantID)
}

// A workspace the platform closed is not its owner's to open again: before a
// deletion could be undone, the operator's was final.
func TestAnOwnerDoesNotUndoAnOperatorsDeletion(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	t.Setenv("FILE_UPLOAD_DIR", t.TempDir())
	rt, pool := openIntegrationRuntime(ctx, t)
	owner, operator := uniqueEmail("closed"), uniqueEmail("operator")
	shop, err := provision(ctx, rt, owner, "Closed Shop")
	require.NoError(t, err)
	home, err := provision(ctx, rt, operator, "Operators Own")
	require.NoError(t, err)
	var ownerID, operatorID string
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM workspace_members WHERE tenant_id = $1 AND email = $2`, shop.TenantID, owner).Scan(&ownerID))
	require.NoError(t, pool.QueryRow(ctx, `SELECT id FROM workspace_members WHERE tenant_id = $1 AND email = $2`, home.TenantID, operator).Scan(&operatorID))
	workspaces := rt.workspaceData()

	for name, by := range map[string]string{"an operator": operatorID, "nobody known": ""} {
		_, _, err = workspaces.Delete(tenant.BypassContext(ctx), shop.TenantID, "Closed Shop", by)
		require.NoError(t, err)
		deleted, err := rt.DeletedWorkspacesForProfile(ctx, uuid.NewString(), owner)
		require.NoError(t, err)
		require.Empty(t, deleted, "deleted by %s", name)
		_, err = rt.RestoreWorkspaceForProfile(ctx, uuid.NewString(), owner, shop.TenantID)
		require.ErrorIs(t, err, erpcontract.ErrDeletedWorkspaceNotFound, "deleted by %s", name)
		_, err = workspaces.Restore(ctx, shop.TenantID, ownerID, true)
		require.True(t, apperr.IsNotFound(err), "deleted by %s: %v", name, err)
		_, err = workspaces.Restore(ctx, shop.TenantID, operatorID, false)
		require.NoError(t, err, "the operator's own restore")
	}
	_, _, err = workspaces.Delete(tenant.BypassContext(ctx), shop.TenantID, "Closed Shop", ownerID)
	require.NoError(t, err)
	_, err = rt.RestoreWorkspaceForProfile(ctx, uuid.NewString(), owner, shop.TenantID)
	require.NoError(t, err, "their own deletion")
}

func customersOf(ctx context.Context, t *testing.T, pool *pgxpool.Pool, tenantID string) int {
	t.Helper()
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM customers WHERE tenant_id = $1 AND full_name LIKE 'Customer of %'`, tenantID).Scan(&n))
	return n
}

func zipText(t *testing.T, archive *zip.Reader, name string) string {
	t.Helper()
	file, err := archive.Open(name)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(file)
	require.NoError(t, err)
	return string(raw)
}
