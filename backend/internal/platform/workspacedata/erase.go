package workspacedata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/storage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// eraseBatch is how many rows of one table go per transaction.
	eraseBatch = 2000
	// erasePasses is how often the tables are gone through before rows that keep
	// appearing count as an error: work queued before the workspace was deleted
	// may still write a row while it is erased.
	erasePasses = 3
)

// erasedName stands where the workspace's name was.
const erasedName = "Erased workspace"

// RunErasure erases every workspace whose time to be restored is over. It does
// nothing on a server that was not told to erase (WORKSPACE_ERASURE_ENABLED).
// One that stopped halfway goes on where it was. A workspace that fails keeps
// its error and does not stop the others.
func (s *Service) RunErasure(ctx context.Context) error {
	if !s.erasureEnabled {
		return nil
	}
	bypass := tenant.BypassContext(ctx)
	if err := s.recordUnrecorded(bypass, ""); err != nil {
		return err
	}
	rows, err := s.db.Query(bypass, `
		SELECT d.tenant_id::text
		  FROM workspace_deletions d JOIN tenants t ON t.id = d.tenant_id
		 WHERE d.status IN ('deleted', 'erasing') AND NOT d.on_hold AND d.erase_after <= now()
		   AND t.deleted_at IS NOT NULL AND t.tenant_type = 'organization' AND NOT COALESCE(t.is_system, false)
		 ORDER BY d.erase_after`)
	if err != nil {
		return err
	}
	due, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	var failed []error
	for _, tenantID := range due {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failed, err)...)
		}
		if err := s.erase(ctx, tenantID); err != nil {
			failed = append(failed, fmt.Errorf("erase workspace %s: %w", tenantID, err))
			if _, saveErr := s.db.Exec(tenant.BypassContext(context.WithoutCancel(ctx)), `
				UPDATE workspace_deletions SET error = left($2, 500), updated_at = now()
				 WHERE tenant_id = $1 AND status IN ('deleted', 'erasing')`, tenantID, err.Error()); saveErr != nil {
				failed = append(failed, saveErr)
			}
		}
	}
	return errors.Join(failed...)
}

func (s *Service) erase(ctx context.Context, tenantID string) error {
	ctx = tenant.BypassContext(ctx)
	tables, err := workspaceTables(ctx, s.db)
	if err != nil {
		return err
	}
	refs, err := tableReferences(ctx, s.db, tables)
	if err != nil {
		return err
	}
	started, err := s.startErasure(ctx, tenantID, tables)
	if err != nil || !started {
		return err
	}
	order := eraseOrder(tables, refs)
	for pass := 1; ; pass++ {
		err := s.eraseTables(ctx, tenantID, order)
		if pass < erasePasses && isStillPointedAt(err) {
			// Such a late row points at one that is about to go: the next pass
			// takes it first.
			continue
		}
		if err != nil {
			return err
		}
		left, total, err := countRows(ctx, s.db, tenantID, tables)
		if err != nil {
			return err
		}
		if total == 0 {
			break
		}
		if pass == erasePasses {
			return fmt.Errorf("%d rows are still there: %v", total, left)
		}
	}
	if err := s.eraseFiles(ctx, tenantID); err != nil {
		return err
	}
	return s.finishErasure(ctx, tenantID)
}

func isStillPointedAt(err error) bool {
	var refused *pgconn.PgError
	return errors.As(err, &refused) && refused.Code == "23503"
}

// startErasure writes what is about to be removed, before anything is. It
// reports false when the workspace was restored or put on hold since it was
// listed. A run that goes on with an earlier one keeps the first count.
func (s *Service) startErasure(ctx context.Context, tenantID string, tables []table) (bool, error) {
	files, err := s.workspaceFiles(ctx, tenantID)
	if err != nil {
		return false, err
	}
	started := false
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		started = false
		q := s.querier(ctx)
		var id, status, name string
		err := q.QueryRow(ctx, `
			SELECT d.id, d.status, t.name
			  FROM workspace_deletions d JOIN tenants t ON t.id = d.tenant_id
			 WHERE d.tenant_id = $1 AND d.status IN ('deleted', 'erasing') AND NOT d.on_hold AND d.erase_after <= now()
			   AND t.deleted_at IS NOT NULL
			   FOR UPDATE OF d`, tenantID).Scan(&id, &status, &name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		started = true
		if status == "erasing" {
			return nil
		}
		planned, total, err := countRows(ctx, q, tenantID, tables)
		if err != nil {
			return err
		}
		raw, err := json.Marshal(planned)
		if err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `
			UPDATE workspace_deletions SET status = 'erasing', planned = $2::jsonb, files_planned = $3, erase_started_at = now(),
			       error = NULL, updated_at = now() WHERE id = $1`, id, string(raw), len(files)); err != nil {
			return err
		}
		return s.auditErasure(ctx, tenantID, "workspace_erasure_started", map[string]any{
			"name": name, "deletion_id": id, "rows": total, "files": len(files),
		})
	})
	return started, err
}

func (s *Service) eraseTables(ctx context.Context, tenantID string, order [][]string) error {
	for _, group := range order {
		for {
			removed, err := s.eraseBatch(ctx, tenantID, group)
			if err != nil {
				return fmt.Errorf("%s: %w", strings.Join(group, ", "), err)
			}
			if removed < eraseBatch || len(group) > 1 {
				break
			}
			if err := ctx.Err(); err != nil {
				return err
			}
		}
	}
	return nil
}

// eraseBatch removes one batch of a group and adds it to the record, in one
// transaction. The database function checks again that this workspace is due.
func (s *Service) eraseBatch(ctx context.Context, tenantID string, group []string) (int64, error) {
	var total int64
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		q := s.querier(ctx)
		// Tables that point at each other go in one statement, whatever they hold.
		if _, err := q.Exec(ctx, `SET LOCAL statement_timeout = '30min'`); err != nil {
			return err
		}
		removed, err := removeRows(ctx, q, tenantID, group)
		if err != nil {
			return err
		}
		total = 0
		for name, n := range removed {
			if n == 0 {
				continue
			}
			total += n
			if _, err := q.Exec(ctx, `
				UPDATE workspace_deletions
				   SET removed = jsonb_set(removed, ARRAY[$2::text], to_jsonb(COALESCE((removed ->> $2)::bigint, 0) + $3::bigint)),
				       updated_at = now()
				 WHERE tenant_id = $1 AND status = 'erasing'`, tenantID, name, n); err != nil {
				return err
			}
		}
		return nil
	})
	return total, err
}

func removeRows(ctx context.Context, q dbpkg.DBTX, tenantID string, group []string) (map[string]int64, error) {
	if len(group) == 1 && isPredictionTable(group[0]) {
		return removePredictions(ctx, q, tenantID, group[0])
	}
	var raw []byte
	if err := q.QueryRow(ctx, `SELECT erase_workspace_rows($1, $2, $3)`, tenantID, group, eraseBatch).Scan(&raw); err != nil {
		return nil, err
	}
	var removed map[string]int64
	return removed, json.Unmarshal(raw, &removed)
}

// workspaceFiles lists the uploads of a workspace and its copies.
func (s *Service) workspaceFiles(ctx context.Context, tenantID string) ([]storage.Object, error) {
	files, err := s.storage()
	if err != nil {
		return nil, err
	}
	var out []storage.Object
	for _, folder := range []string{filesFolder(tenantID), storage.PrivateFolder(tenantID), exportsFolder(tenantID)} {
		found, err := files.List(ctx, folder)
		if err != nil {
			return nil, fmt.Errorf("list the files of the workspace: %w", err)
		}
		out = append(out, found...)
	}
	return out, nil
}

// eraseFiles asks before every file whether the workspace is still to be
// erased: files are what takes longest, and a hold can come in meanwhile.
func (s *Service) eraseFiles(ctx context.Context, tenantID string) error {
	found, err := s.workspaceFiles(ctx, tenantID)
	if err != nil {
		return err
	}
	files, err := s.storage()
	if err != nil {
		return err
	}
	for i, object := range found {
		var due bool
		if err := s.db.QueryRow(ctx, `SELECT workspace_is_being_erased($1)`, tenantID).Scan(&due); err != nil {
			return err
		}
		if !due {
			return errors.New("the workspace is no longer due to be erased")
		}
		if err := files.Delete(ctx, object.Key); err != nil {
			return fmt.Errorf("delete a file of the workspace: %w", err)
		}
		if (i+1)%100 != 0 && i+1 != len(found) {
			continue
		}
		if _, err := s.db.Exec(ctx, `
			UPDATE workspace_deletions SET files_removed = files_removed + $2, updated_at = now()
			 WHERE tenant_id = $1 AND status = 'erasing'`, tenantID, i%100+1); err != nil {
			return err
		}
	}
	return nil
}

// finishErasure blanks the workspace's own row and closes the record. The row
// stays because records of the host point at it (what LinearBits billed), and
// it says nothing about whose it was.
func (s *Service) finishErasure(ctx context.Context, tenantID string) error {
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		q := s.querier(ctx)
		var id string
		var rows int64
		if err := q.QueryRow(ctx, `
			UPDATE workspace_deletions SET status = 'erased', erased_at = now(), error = NULL, updated_at = now()
			 WHERE tenant_id = $1 AND status = 'erasing' AND NOT on_hold
			 RETURNING id, (SELECT COALESCE(sum(value::bigint), 0) FROM jsonb_each_text(removed))::bigint`,
			tenantID).Scan(&id, &rows); err != nil {
			return fmt.Errorf("close the record of the erasure: %w", err)
		}
		if _, err := q.Exec(ctx, `
			UPDATE tenants
			   SET name = $2, host = NULL, code = NULL, logo_url = NULL, industry = NULL, settings = '{}'::jsonb, tags = '{}',
			       created_by = NULL, created_by_id = NULL, owner_profile_id = NULL, oidc_enabled = false, oidc_provider_label = NULL,
			       oidc_issuer = NULL, oidc_client_id = NULL, oidc_domain_allowlist = '[]'::jsonb,
			       updated_at = now()
			 WHERE id = $1 AND deleted_at IS NOT NULL`, tenantID, erasedName); err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `DELETE FROM tenant_oidc_secrets WHERE tenant_id = $1`, tenantID); err != nil {
			return err
		}
		return s.auditErasure(ctx, tenantID, "workspace_erased", map[string]any{"deletion_id": id, "rows": rows})
	})
	if err == nil {
		logging.InfraEvent(ctx, slog.LevelInfo, "job.workspace_erasure.finished", slog.String("tenant_id", tenantID))
	}
	return err
}

// auditErasure records an erasure with the platform's own workspace: the
// erased one takes its audit log with it.
func (s *Service) auditErasure(ctx context.Context, tenantID, action string, details map[string]any) error {
	details["erased_tenant_id"] = tenantID
	return s.audit(ctx, tenant.SystemTenantID, action, details)
}
