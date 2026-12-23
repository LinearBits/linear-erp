package workspacedata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxExportAttempts is how often a copy is tried before the owner is told it
// failed and can ask again.
const maxExportAttempts = 3

// Export is one full copy an owner asked for.
type Export struct {
	ID           string     `json:"id"`
	Status       string     `json:"status"`
	SizeBytes    *int64     `json:"size_bytes,omitempty"`
	RecordCount  *int64     `json:"record_count,omitempty"`
	FileCount    *int       `json:"file_count,omitempty"`
	FilesMissing int        `json:"files_missing"`
	RequestedBy  string     `json:"requested_by,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
}

const exportColumns = `e.id, e.status, e.size_bytes, e.record_count, e.file_count, e.files_missing,
	COALESCE((SELECT COALESCE(NULLIF(u.full_name, ''), u.email) FROM users u WHERE u.id = e.requested_by_id AND u.tenant_id = e.tenant_id), ''),
	e.created_at, e.finished_at, e.expires_at`

func scanExport(row pgx.Row) (Export, error) {
	var e Export
	err := row.Scan(&e.ID, &e.Status, &e.SizeBytes, &e.RecordCount, &e.FileCount, &e.FilesMissing,
		&e.RequestedBy, &e.CreatedAt, &e.FinishedAt, &e.ExpiresAt)
	return e, err
}

// RequestExport queues a full copy of the caller's workspace. Asking again
// while one is being made returns that one.
func (s *Service) RequestExport(ctx context.Context, tenantID, userID string) (Export, error) {
	if len(s.linkKey) == 0 {
		return Export{}, apperr.ServiceUnavailable("this server has no signing key for downloads")
	}
	var export Export
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		q := s.querier(ctx)
		var id string
		err := q.QueryRow(ctx, `
			INSERT INTO workspace_exports (tenant_id, requested_by_id) VALUES ($1, $2)
			ON CONFLICT (tenant_id) WHERE status IN ('queued', 'running') DO NOTHING
			RETURNING id`, tenantID, userID).Scan(&id)
		created := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		export, err = scanExport(q.QueryRow(ctx, `
			SELECT `+exportColumns+` FROM workspace_exports e
			 WHERE e.tenant_id = $1 AND (e.id = $2 OR ($2 = '' AND e.status IN ('queued', 'running')))`, tenantID, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return dbpkg.ErrStaleSnapshot // another request's copy, committed after this snapshot
		}
		if err != nil || !created {
			return err
		}
		return s.audit(ctx, tenantID, "workspace_copy_requested", map[string]any{"export_id": id})
	})
	return export, err
}

// Exports lists the workspace's latest copies, newest first.
func (s *Service) Exports(ctx context.Context, tenantID string) ([]Export, error) {
	rows, err := s.querier(ctx).Query(ctx, `
		SELECT `+exportColumns+` FROM workspace_exports e
		 WHERE e.tenant_id = $1 ORDER BY e.created_at DESC LIMIT 10`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Export{}
	for rows.Next() {
		export, err := scanExport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, export)
	}
	return out, rows.Err()
}

// ExportLink returns a link that starts the download of a finished copy. It is
// recorded: a copy holds everything the workspace has.
func (s *Service) ExportLink(ctx context.Context, tenantID, exportID string) (link string, until time.Time, err error) {
	err = s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		var expires time.Time
		err := s.querier(ctx).QueryRow(ctx, `
			SELECT expires_at FROM workspace_exports
			 WHERE tenant_id = $1 AND id = $2 AND status = 'ready' AND expires_at > $3`,
			tenantID, exportID, s.now()).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.Conflict("this copy is no longer available; make a new one")
		}
		if err != nil {
			return err
		}
		until = s.now().Add(linkLifetime)
		if expires.Before(until) {
			until = expires
		}
		link = s.link(exportID, until)
		return s.audit(ctx, tenantID, "workspace_copy_downloaded", map[string]any{"export_id": exportID})
	})
	return link, until, err
}

// OpenExport opens the file behind a download link. The caller closes it.
func (s *Service) OpenExport(ctx context.Context, exportID, expires, sig string) (file io.ReadCloser, size int64, name string, err error) {
	if !s.linkIsValid(exportID, expires, sig) {
		return nil, 0, "", apperr.Forbidden("this download link has expired; open the workspace and download again")
	}
	var key string
	var created time.Time
	// The signature names the copy, and no workspace is known yet.
	err = s.db.QueryRow(tenant.BypassContext(ctx), `
		SELECT file_key, COALESCE(size_bytes, 0), created_at FROM workspace_exports
		 WHERE id = $1 AND status = 'ready' AND expires_at > $2`, exportID, s.now()).Scan(&key, &size, &created)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, "", apperr.NotFound("WorkspaceExport", exportID)
	}
	if err != nil {
		return nil, 0, "", err
	}
	files, err := s.storage()
	if err != nil {
		return nil, 0, "", err
	}
	file, err = files.Download(ctx, key)
	return file, size, "workspace-copy-" + created.UTC().Format("2006-01-02") + ".zip", err
}

type queuedExport struct {
	id, tenantID string
	attempts     int
}

// RunExports makes every copy that was asked for and removes the files of those
// whose time is over. The caller holds the job's lock, so a copy marked as
// running belongs to a server that stopped, and starts again.
func (s *Service) RunExports(ctx context.Context) error {
	files, err := s.storage()
	if err != nil {
		return err
	}
	bypass := tenant.BypassContext(ctx)
	expireErr := s.expireExports(bypass, files.Delete)
	if _, err := s.db.Exec(bypass, `
		UPDATE workspace_exports SET status = 'failed', error = 'the server stopped while making it', finished_at = now(), updated_at = now()
		 WHERE status = 'running' AND attempts >= $1`, maxExportAttempts); err != nil {
		return errors.Join(expireErr, err)
	}
	for ctx.Err() == nil {
		var next queuedExport
		err := s.db.QueryRow(bypass, `
			UPDATE workspace_exports e SET status = 'running', attempts = attempts + 1, started_at = now(), updated_at = now()
			 WHERE e.id = (SELECT id FROM workspace_exports WHERE status IN ('queued', 'running') ORDER BY attempts, created_at LIMIT 1)
			 RETURNING e.id, e.tenant_id::text, e.attempts`).Scan(&next.id, &next.tenantID, &next.attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return errors.Join(expireErr, err)
		}
		if err := s.makeExport(ctx, next); err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "job.workspace_export.failed",
				slog.String("export_id", next.id), slog.Int("attempts", next.attempts), logging.ErrorAttr(err))
			status := "queued"
			if next.attempts >= maxExportAttempts {
				status = "failed"
			}
			if _, saveErr := s.db.Exec(tenant.BypassContext(context.WithoutCancel(ctx)), `
				UPDATE workspace_exports SET status = $2, error = left($3, 500), updated_at = now(),
				       finished_at = CASE WHEN $2 = 'failed' THEN now() END
				 WHERE id = $1 AND status = 'running'`, next.id, status, err.Error()); saveErr != nil {
				return errors.Join(expireErr, saveErr)
			}
			if status == "queued" {
				return expireErr // the next tick tries again
			}
		}
	}
	return expireErr
}

// makeExport writes the ZIP to a temporary file first: a store takes a file
// whose size it knows, and half a copy never appears in it.
func (s *Service) makeExport(ctx context.Context, next queuedExport) error {
	var live bool
	if err := s.db.QueryRow(tenant.BypassContext(ctx),
		`SELECT EXISTS (SELECT 1 FROM tenants WHERE id = $1 AND deleted_at IS NULL)`, next.tenantID).Scan(&live); err != nil {
		return err
	}
	if !live {
		return errors.New("the workspace was deleted")
	}
	files, err := s.storage()
	if err != nil {
		return err
	}
	file, err := os.CreateTemp("", "workspace-copy-*.zip")
	if err != nil {
		return err
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	doc, err := s.copyWorkspace(ctx, next.tenantID, files, file)
	if err != nil {
		return err
	}
	size, err := file.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	key := exportsFolder(next.tenantID) + uuid.NewString() + ".zip"
	if err := files.Upload(ctx, key, file, "application/zip"); err != nil {
		return err
	}
	tag, err := s.db.Exec(tenant.BypassContext(ctx), `
		UPDATE workspace_exports SET status = 'ready', file_key = $2, size_bytes = $3, record_count = $4, file_count = $5,
		       files_missing = $6, error = NULL, finished_at = now(), expires_at = $7, updated_at = now()
		 WHERE id = $1 AND status = 'running'`,
		next.id, key, size, doc.RecordCount, doc.Files.Count, len(doc.Files.Missing), s.now().AddDate(0, 0, s.keepDays))
	if err == nil && tag.RowsAffected() != 1 {
		err = fmt.Errorf("copy %s is no longer being made", next.id)
	}
	if err != nil {
		return errors.Join(err, files.Delete(ctx, key))
	}
	return nil
}

func (s *Service) expireExports(ctx context.Context, remove func(context.Context, string) error) error {
	rows, err := s.db.Query(ctx, `SELECT id, file_key FROM workspace_exports WHERE status = 'ready' AND expires_at <= $1`, s.now())
	if err != nil {
		return err
	}
	due := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			rows.Close()
			return err
		}
		due[id] = key
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var failed []error
	for id, key := range due {
		if err := remove(ctx, key); err != nil {
			failed = append(failed, err)
			continue
		}
		if _, err := s.db.Exec(ctx, `UPDATE workspace_exports SET status = 'expired', file_key = NULL, updated_at = now() WHERE id = $1`, id); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// audit records what was done to a workspace in the transaction of ctx.
func (s *Service) audit(ctx context.Context, tenantID, action string, details map[string]any) error {
	entry := audit.NewEntry(ctx, "Tenant", tenantID, action)
	entry.TenantID, entry.CompanyID = tenantID, ""
	entry.Severity = audit.SeverityHigh
	entry.Metadata = details
	return audit.Insert(ctx, s.querier(ctx), entry)
}
