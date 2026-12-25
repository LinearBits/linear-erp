//go:build integration

package workspacedata_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	_ "github.com/LinearBits/linear-erp/internal/modules/allimports"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/workspacedata"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func workspaceConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := testutil.Config()
	cfg.FileUploadDir = t.TempDir()
	cfg.JWTSecret = strings.Repeat("k", 32)
	cfg.WorkspaceDeletionGraceDays, cfg.WorkspaceExportKeepDays = 30, 7
	return cfg
}

func putFile(t *testing.T, root, key string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(key))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("file "+key), 0o600))
}

// Making a database with rows in every table takes most of the time, so the
// tests that need one share it.
func TestWorkspaceData_OnRowsInEveryTable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	db := newFilledDatabase(t, ctx)
	t.Run("a copy holds every record and no secret", func(t *testing.T) { testCopy(t, ctx, db) })
	t.Run("erasing takes one workspace and nothing of another", func(t *testing.T) { testErasure(t, ctx, db) })
	t.Run("a row written meanwhile goes too", func(t *testing.T) { testLateRow(t, ctx, db) })
	t.Run("a hold stops the removal of files too", func(t *testing.T) { testHoldOverFiles(t, ctx, db) })
	t.Run("predictions are copied and go with the workspace", func(t *testing.T) { testPredictions(t, ctx, db) })
}

// A store takes longer over thousands of files than the database over the rows,
// so that is when a request to keep the data is most likely to come in.
func testHoldOverFiles(t *testing.T, ctx context.Context, db *filledDatabase) {
	tenantID := uuid.NewString()
	_, err := db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'disputed')`, tenantID)
	require.NoError(t, err)
	cfg := workspaceConfig(t)
	cfg.WorkspaceErasureEnabled = true
	service := workspacedata.New(cfg, db, postgres.NewTxManager(db))
	for range 150 {
		putFile(t, cfg.FileUploadDir, tenantID+"/c1/"+uuid.NewString()+".pdf")
	}
	_, _, err = service.Delete(ctx, tenantID, "disputed", "")
	require.NoError(t, err)
	_, err = db.Exec(ctx, `UPDATE workspace_deletions SET deleted_at = now() - interval '31 days', erase_after = now() - interval '1 day' WHERE tenant_id = $1`, tenantID)
	require.NoError(t, err)
	_, err = db.Exec(ctx, `
		CREATE FUNCTION hold_after_files() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			NEW.on_hold := true; NEW.hold_reason := 'A court asked for the records';
			RETURN NEW;
		END $$;
		CREATE TRIGGER hold_after_files BEFORE UPDATE ON workspace_deletions FOR EACH ROW
			WHEN (NEW.files_removed = 100 AND OLD.files_removed = 0) EXECUTE FUNCTION hold_after_files();`)
	require.NoError(t, err)
	require.Error(t, service.RunErasure(ctx), "it went on although the data has to be kept")
	left, err := service.Preview(ctx, tenantID)
	require.NoError(t, err)
	require.Equal(t, 50, left.Files, "files removed after the hold")

	require.NoError(t, service.RunErasure(ctx))
	require.NoError(t, service.Hold(ctx, tenantID, "operator", false, ""))
	require.NoError(t, service.RunErasure(ctx))
	left, err = service.Preview(ctx, tenantID)
	require.NoError(t, err)
	require.Zero(t, left.Files)
}

// An event that was queued before the workspace was deleted sets up a posting
// account just after those were erased, so the account it points at cannot go.
func testLateRow(t *testing.T, ctx context.Context, db *filledDatabase) {
	late := db.addWorkspace(t, ctx, "late")
	cfg := workspaceConfig(t)
	cfg.WorkspaceErasureEnabled = true
	service := workspacedata.New(cfg, db, postgres.NewTxManager(db))
	_, _, err := service.Delete(ctx, late, "late", "")
	require.NoError(t, err)
	_, err = db.Exec(ctx, `UPDATE workspace_deletions SET deleted_at = now() - interval '31 days', erase_after = now() - interval '1 day' WHERE tenant_id = $1`, late)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DROP TRIGGER IF EXISTS write_late_row ON posting_accounts; DROP TABLE IF EXISTS late_rows; DROP FUNCTION IF EXISTS write_late_row();`)
	})
	_, err = db.Exec(ctx, `
		CREATE TABLE late_rows AS SELECT p.tenant_id AS owner_tenant_id, p.company_id, p.symbol, p.account_id, false AS written FROM posting_accounts p WHERE tenant_id = '`+late+`' LIMIT 1;
		CREATE FUNCTION write_late_row() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			UPDATE late_rows SET written = true WHERE NOT written;
			IF FOUND THEN
				INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id) SELECT owner_tenant_id, company_id, 'late', account_id FROM late_rows;
			END IF;
			RETURN NULL;
		END $$;
		CREATE TRIGGER write_late_row AFTER DELETE ON posting_accounts FOR EACH STATEMENT EXECUTE FUNCTION write_late_row();`)
	require.NoError(t, err)
	require.NoError(t, service.RunErasure(ctx))
	var written bool
	require.NoError(t, db.QueryRow(ctx, `SELECT written FROM late_rows`).Scan(&written))
	require.True(t, written)
	left, err := service.Preview(ctx, late)
	require.NoError(t, err)
	require.Zero(t, left.Total, "%v", left.Rows)
}

// One workspace with rows in every table is erased. An active workspace, a
// restored one, one that can still be restored, one on hold and the platform's
// own hold rows in every table too, and keep each of them.
func testErasure(t *testing.T, ctx context.Context, db *filledDatabase) {
	gone := db.addWorkspace(t, ctx, "gone")
	active := db.addWorkspace(t, ctx, "active")
	restored := db.addWorkspace(t, ctx, "restored")
	recent := db.addWorkspace(t, ctx, "recent")
	held := db.addWorkspace(t, ctx, "held")
	neighbours := []string{active, restored, recent, held, tenant.SystemTenantID}

	cfg := workspaceConfig(t)
	off := workspacedata.New(cfg, db, postgres.NewTxManager(db))
	cfg.WorkspaceErasureEnabled = true
	service := workspacedata.New(cfg, db, postgres.NewTxManager(db))

	for _, tenantID := range append([]string{gone}, neighbours[:4]...) {
		putFile(t, cfg.FileUploadDir, tenantID+"/c1/"+uuid.NewString()+".pdf")
		putFile(t, cfg.FileUploadDir, storage.PrivateFolder(tenantID)+"c1/"+uuid.NewString())
		putFile(t, cfg.FileUploadDir, "workspace-exports/"+tenantID+"/"+uuid.NewString()+".zip")
	}
	for tenantID, name := range map[string]string{gone: "gone", restored: "restored", recent: "recent", held: "held"} {
		_, _, err := service.Delete(ctx, tenantID, name, rowID(db, tenantID, "workspace_members", 0))
		require.NoError(t, err)
		if tenantID == recent {
			continue
		}
		_, err = db.Exec(ctx, `UPDATE workspace_deletions SET deleted_at = now() - interval '31 days', erase_after = now() - interval '1 day' WHERE tenant_id = $1`, tenantID)
		require.NoError(t, err)
	}
	var err error
	_, err = service.Restore(ctx, restored, "", true)
	require.ErrorContains(t, err, "time to restore", "the owner restored it after the time was over")
	_, err = service.Restore(ctx, restored, "operator", false)
	require.NoError(t, err)
	require.NoError(t, service.Hold(ctx, held, "operator", true, "A court asked for the records"))

	before := map[string]map[string]string{}
	for _, tenantID := range neighbours {
		before[tenantID] = db.fingerprints(t, ctx, tenantID)
	}
	hostBefore := db.hostFingerprints(t, ctx)
	planned, err := service.Preview(ctx, gone)
	require.NoError(t, err)
	for _, table := range db.tables {
		require.Positive(t, planned.Rows[table], "%s has no rows, so this proves nothing about it", table)
	}
	require.Equal(t, 3, planned.Files)

	require.NoError(t, off.RunErasure(ctx))
	still, err := service.Preview(ctx, gone)
	require.NoError(t, err)
	require.Equal(t, planned, still, "a server that was not told to erase removed something")

	// A file store that cannot be reached stops it before it starts.
	unreadable := cfg
	unreadable.StorageProvider = "nowhere"
	require.Error(t, workspacedata.New(unreadable, db, postgres.NewTxManager(db)).RunErasure(ctx))
	still, err = service.Preview(ctx, gone)
	require.NoError(t, err)
	require.Equal(t, planned.Rows, still.Rows)

	// A run that is stopped halfway goes on where it was.
	stopped, stop := context.WithCancel(ctx)
	go func() {
		for stopped.Err() == nil {
			var tables int
			if err := db.QueryRow(ctx, `SELECT count(*) FROM workspace_deletions d, jsonb_object_keys(d.removed) WHERE d.tenant_id = $1`, gone).Scan(&tables); err == nil && tables > 20 {
				stop()
			}
		}
	}()
	require.Error(t, service.RunErasure(stopped))
	stop()
	half, err := service.Preview(ctx, gone)
	require.NoError(t, err)
	require.Positive(t, half.Total)
	require.Less(t, half.Total, planned.Total)
	_, err = service.Restore(ctx, gone, "operator", false)
	require.ErrorContains(t, err, "being erased", "half a workspace was restored")

	require.NoError(t, service.RunErasure(ctx))
	require.NoError(t, service.RunErasure(ctx), "a second run finds nothing to do")

	left, err := service.Preview(ctx, gone)
	require.NoError(t, err)
	require.Zero(t, left.Total, "%v", left.Rows)
	require.Zero(t, left.Files)
	list, err := service.Deletions(ctx)
	require.NoError(t, err)
	require.Len(t, list, 3)
	record := list[2]
	require.Equal(t, gone, record.TenantID)
	require.Equal(t, "erased", record.Status)
	require.Equal(t, "Erased workspace", record.Name)
	require.Equal(t, planned.Rows, record.Planned, "the plan was not written before anything was removed")
	require.Equal(t, record.Planned, record.Removed, "what was removed is not what was planned")
	require.Equal(t, 3, record.FilesRemoved)
	var blank bool
	require.NoError(t, db.QueryRow(ctx, `SELECT host IS NULL AND code IS NULL AND logo_url IS NULL AND settings = '{}' FROM tenants WHERE id = $1`, gone).Scan(&blank))
	require.True(t, blank, "the workspace's own row still says whose it was")

	for _, tenantID := range neighbours {
		after := db.fingerprints(t, ctx, tenantID)
		if tenantID == tenant.SystemTenantID {
			// The erasure is recorded here: the erased audit log is gone.
			require.NotEqual(t, before[tenantID]["audit_logs"], after["audit_logs"])
			delete(before[tenantID], "audit_logs")
			delete(after, "audit_logs")
		}
		require.Equal(t, before[tenantID], after, "workspace %s changed", tenantID)
	}
	require.Equal(t, hostBefore, db.hostFingerprints(t, ctx), "a table of the host changed")
	for _, tenantID := range neighbours[:4] {
		contents, err := service.Preview(ctx, tenantID)
		require.NoError(t, err)
		require.Equal(t, 3, contents.Files, "files of %s", tenantID)
	}
}

// The functions that run as the owner of the tables ask their guards of the real
// tables. A session looks through its own temporary tables first unless a
// function says otherwise, so anyone who can run SQL as the server could put up
// a record of a deletion, or of an approved request, that nobody made.
func TestErasureGuards_ReadNoTemporaryTable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID := uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Active shop", "Active shop")
	_, err := db.Exec(ctx, `INSERT INTO audit_logs (tenant_id, company_id, action, entity_name, entity_id, metadata) VALUES ($1, $2, 'void', 'Sale', 'sale-1', '{"reason":"told to"}')`, tenantID, companyID)
	require.NoError(t, err)
	for name, call := range map[string]string{
		"erase": `CREATE TEMP TABLE workspace_deletions ON COMMIT DROP AS SELECT '` + tenantID + `'::uuid AS tenant_id, 'erasing' AS status, false AS on_hold, now() - interval '1 day' AS erase_after;
			CREATE TEMP TABLE tenants ON COMMIT DROP AS SELECT '` + tenantID + `'::uuid AS id, now() AS deleted_at, 'organization' AS tenant_type, false AS is_system;
			SELECT erase_workspace_rows('` + tenantID + `', ARRAY['audit_logs'], 10)`,
		"redact": `SELECT set_config('app.tenant_id', '` + tenantID + `', true);
			CREATE TEMP TABLE privacy_requests ON COMMIT DROP AS SELECT 'r' AS id, '` + tenantID + `'::uuid AS tenant_id, 'erase' AS kind, 'completed' AS status, 'sale-1' AS person_id;
			SELECT redact_erased_person('r', ARRAY['sale-1'], ARRAY['reason'], ARRAY[]::text[], ARRAY[]::text[])`,
	} {
		tx, err := db.Begin(ctx)
		require.NoError(t, err)
		_, err = tx.Exec(ctx, call)
		require.NoError(t, tx.Rollback(ctx))
		var refused *pgconn.PgError
		if !errors.As(err, &refused) || refused.Code != "42501" {
			t.Errorf("%s believed a temporary table: %v", name, err)
		}
	}
}

// Removing a row makes the database look for rows that still point at it, in
// every workspace's part of the table. Without an index that reads the whole
// table once per row, and a workspace of ordinary size is never done.
func TestErasure_FindsPointingRowsWithAnIndex(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	// The tables a workspace can have thousands of rows in.
	many := []string{
		"comments", "customers", "entity_revisions", "invoices", "journals", "leave_requests", "payments", "payslips",
		"product_variants", "products", "purchase_orders", "returns", "sales", "sales_orders", "transaction_ledgers", "vendors", "batches",
	}
	rows, err := db.Query(ctx, `
		SELECT k.conrelid::regclass || ' (' || (SELECT string_agg(a.attname, ', ' ORDER BY a.attname) FROM pg_attribute a
		                                         WHERE a.attrelid = k.conrelid AND a.attnum = ANY (k.conkey)) || ') -> ' || t.relname
		  FROM pg_constraint k JOIN pg_class t ON t.oid = k.confrelid
		 WHERE k.contype = 'f' AND t.relname = ANY ($1)
		   AND NOT EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = k.conrelid AND i.indkey[0] = ANY (k.conkey))
		 ORDER BY 1`, many)
	require.NoError(t, err)
	missing, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.Empty(t, missing)
}

// The database refuses to erase a workspace that is not marked as being
// erased, whoever asks and whatever the server believes.
func TestEraseWorkspaceRows_RefusesAWorkspaceThatIsNotDue(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID := uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, uuid.NewString(), "Erase guard", "Erase guard company")
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM workspace_deletions WHERE tenant_id = $1`, tenantID)
		_, _ = db.Exec(context.Background(), `UPDATE tenants SET deleted_at = now() WHERE id = $1`, tenantID)
	})
	erase := func(tables ...string) error {
		_, err := db.Exec(ctx, `SELECT erase_workspace_rows($1, $2, 10)`, tenantID, tables)
		return err
	}
	set := func(sql string) {
		t.Helper()
		_, err := db.Exec(ctx, sql, tenantID)
		require.NoError(t, err)
	}
	const refused = "not due to be erased"
	require.ErrorContains(t, erase("brands"), refused, "an active workspace")
	set(`INSERT INTO workspace_deletions (tenant_id, status, deleted_at, erase_after, planned, erase_started_at)
		VALUES ($1, 'erasing', now() - interval '10 days', now() - interval '1 day', '{}', now())`)
	require.ErrorContains(t, erase("brands"), refused, "a workspace that is not deleted")
	set(`UPDATE tenants SET deleted_at = now(), tenant_type = 'personal' WHERE id = $1`)
	require.ErrorContains(t, erase("brands"), refused, "a member's personal workspace")
	set(`UPDATE tenants SET tenant_type = 'organization' WHERE id = $1`)
	set(`UPDATE workspace_deletions SET on_hold = true, hold_reason = 'dispute' WHERE tenant_id = $1`)
	require.ErrorContains(t, erase("brands"), refused, "a workspace on hold")
	set(`UPDATE workspace_deletions SET on_hold = false, erase_after = now() + interval '1 hour' WHERE tenant_id = $1`)
	require.ErrorContains(t, erase("brands"), refused, "a workspace that can still be restored")
	conn, err := db.Acquire(ctx)
	require.NoError(t, err)
	defer conn.Release()
	defer func() { _, _ = conn.Exec(context.Background(), `DROP TABLE IF EXISTS pg_temp.workspace_deletions`) }()
	_, err = conn.Exec(ctx, `CREATE TEMP TABLE workspace_deletions AS SELECT gen_random_uuid() AS tenant_id, 'erasing'::text AS status, false AS on_hold, now() - interval '1 hour' AS erase_after`)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `UPDATE pg_temp.workspace_deletions SET tenant_id = $1`, tenantID)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `SELECT erase_workspace_rows($1, '{brands}', 10)`, tenantID)
	require.ErrorContains(t, err, refused, "a session cannot put a table of its own in front of the record")
	set(`UPDATE workspace_deletions SET erase_after = now() - interval '1 hour' WHERE tenant_id = $1`)
	for _, name := range []string{"tenants", "workspace_deletions", "profiles", "interview_sessions", "schema_migrations", "companies; DROP TABLE x"} {
		require.ErrorContains(t, erase(name), "does not hold the rows of a workspace", name)
	}
	require.NoError(t, erase("brands"))

	_, err = db.Exec(ctx, `UPDATE workspace_deletions SET erase_after = deleted_at + interval '6 days' WHERE tenant_id = $1`, tenantID)
	require.ErrorContains(t, err, "workspace_deletions_grace_check")
}

// While a release is rolled out the old server still deletes workspaces, and
// knows of no deletion records.
func TestDeletedWithoutARecord_CanBeRestoredAndIsErasedInTime(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	service := workspacedata.New(workspaceConfig(t), db, postgres.NewTxManager(db))
	deleted := func(kind string) string {
		id := uuid.NewString()
		testutil.SeedIntegrationTenantAndCompany(ctx, t, db, id, uuid.NewString(), "Deleted by the old server", "A company")
		_, err := db.Exec(ctx, `UPDATE tenants SET deleted_at = now(), is_active = false, tenant_type = $2 WHERE id = $1`, id, kind)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = db.Exec(context.Background(), `DELETE FROM workspace_deletions WHERE tenant_id = $1`, id)
			_, _ = db.Exec(context.Background(), `UPDATE tenants SET deleted_at = now() WHERE id = $1`, id)
		})
		return id
	}
	listed, restored, personal := deleted("organization"), deleted("organization"), deleted("personal")

	// Nobody knows whether its owner or an operator deleted it, so an operator decides.
	_, err := service.Restore(ctx, restored, "", true)
	require.ErrorContains(t, err, "not found")
	_, err = service.Restore(ctx, restored, "", false)
	require.NoError(t, err)
	for range 2 {
		list, err := service.Deletions(ctx)
		require.NoError(t, err)
		found := map[string]int{}
		for _, d := range list {
			found[d.TenantID]++
			if d.TenantID == listed {
				require.WithinDuration(t, time.Now().AddDate(0, 0, 30), d.EraseAfter, time.Hour)
			}
		}
		require.Equal(t, 1, found[listed])
		require.Zero(t, found[restored])
		require.Zero(t, found[personal])
	}
}
