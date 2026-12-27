package service

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	rowsPerStep    = 50
	maxAttempts    = 5
	retryDelay     = 10 * time.Second
	importsPerPass = 20
)

type dueImport struct {
	ID, TenantID, CompanyID, UserID string
	Undo                            bool
}

// RunDue brings in, or takes back, the rows of every import that waits for it,
// a few rows of each at a time so a long file does not hold up a short one.
func (s *ImportService) RunDue(ctx context.Context) {
	s.cleanUp(ctx)
	for ctx.Err() == nil {
		due, err := s.dueImports(ctx)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelError, "imports.list_failed", logging.ErrorAttr(err))
			return
		}
		if len(due) == 0 {
			return
		}
		for _, d := range due {
			if ctx.Err() != nil {
				return
			}
			s.step(ctx, d)
		}
	}
}

func (s *ImportService) dueImports(ctx context.Context) ([]dueImport, error) {
	rows, err := s.db.Query(tenant.BypassContext(ctx), `
		SELECT h.id, h.tenant_id::text, h.company_id, COALESCE(CASE WHEN h.status = 'rolling_back' THEN h.undone_by_id ELSE h.started_by_id END, ''),
		       h.status = 'rolling_back'
		  FROM import_histories h
		  JOIN tenants t ON t.id = h.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true)
		 WHERE h.entity IS NOT NULL AND h.status IN ('pending', 'in_progress', 'rolling_back')
		   AND (h.attempts = 0 OR h.last_run_at IS NULL OR h.last_run_at < $1::timestamptz - h.attempts * $2 * interval '1 second')
		 ORDER BY h.last_run_at NULLS FIRST, h.id LIMIT $3`, s.now(), int(retryDelay.Seconds()), importsPerPass)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[dueImport])
}

// step does the next rows of one import as the person who asked for it: their
// rights are read again each time, so an import ends when they lose them.
func (s *ImportService) step(ctx context.Context, d dueImport) {
	scoped := tenant.WithScope(ctx, tenant.Scope{TenantID: d.TenantID, CompanyID: d.CompanyID})
	err := s.accountOpen(scoped, d.UserID)
	if err == nil {
		var userCtx context.Context
		userCtx, err = plugincaps.ContextForUser(scoped, s.authz, plugincaps.AuthorizeRequest{UserID: d.UserID, TenantID: d.TenantID, CompanyID: d.CompanyID})
		if err == nil {
			err = s.advance(audit.OnlyCommitted(userCtx), d)
		}
	}
	if err == nil {
		return
	}
	// Refused as a whole: the person may no longer do it, or the app is off.
	refused := apperr.IsClientStatus(err)
	if !refused {
		logging.InfraEvent(scoped, slog.LevelError, "imports.step_failed", slog.String("import_id", d.ID), logging.ErrorAttr(err))
	}
	if err := s.noteFailure(scoped, d.ID, refused, err); err != nil {
		logging.InfraEvent(scoped, slog.LevelError, "imports.note_failed", slog.String("import_id", d.ID), logging.ErrorAttr(err))
	}
}

// accountOpen refuses somebody who can no longer sign in: a suspended account
// keeps its roles.
func (s *ImportService) accountOpen(ctx context.Context, userID string) error {
	var active *bool
	var status string
	err := s.db.QueryRow(ctx, `SELECT is_active, COALESCE(status, '') FROM workspace_members WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL`,
		userID, tenant.FromContext(ctx).TenantID).Scan(&active, &status)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err != nil || !identity.AccountUsable(active, status) {
		return apperr.Forbidden("the account that asked for this can no longer sign in")
	}
	return nil
}

func (s *ImportService) advance(ctx context.Context, d dueImport) error {
	transaction := s.tx.WithTx
	if d.Undo {
		// A sale that commits while the undo looks for uses of a record has to
		// be seen, which a snapshot taken before it does not.
		transaction = func(ctx context.Context, fn dbpkg.TxFunc) error { return dbpkg.WithReadCommittedTx(ctx, s.tx, fn) }
	}
	return transaction(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		run, err := s.load(ctx, d.ID, true)
		if err != nil {
			return err
		}
		switch run.Status {
		case importPending, importRunning:
			return s.bringNext(ctx, run)
		case importUndoing:
			return s.undoNext(ctx, run)
		}
		return nil // stopped meanwhile
	})
}

func (s *ImportService) bringNext(ctx context.Context, run ImportRun) error {
	if err := s.may(ctx, run.Entity, run.OnMatch, run.MatchField); err != nil {
		return err
	}
	rows, err := s.nextRows(ctx, run.ID, []string{rowToCreate, rowToUpdate}, false, rowsPerStep)
	if err != nil {
		return err
	}
	for i := range rows {
		if err := s.bring(ctx, run, &rows[i], run.attempts > 1); err != nil {
			return err
		}
	}
	if err := s.saveRows(ctx, run.ID, rows); err != nil {
		return err
	}
	if len(rows) < rowsPerStep {
		return s.finish(ctx, run, "", "")
	}
	return s.saveProgress(ctx, run, importRunning)
}

// saveProgress writes the figures the import history shows.
func (s *ImportService) saveProgress(ctx context.Context, run ImportRun, status string) error {
	counts, err := s.counts(ctx, run.ID)
	if err != nil {
		return err
	}
	processed := run.Total - counts.waiting()
	_, err = s.querier(ctx).Exec(ctx, `
		UPDATE import_histories
		   SET status = $3, started_at = COALESCE(started_at, $4), last_run_at = $4, attempts = 0, updated_at = $4,
		       processed_records = $5, successful_records = $6, updated_records = $7, skipped_records = $8, failed_records = $9,
		       progress_percentage = $10, undone_records = $11, kept_records = $12, metadata = metadata - 'problem'
		 WHERE tenant_id = $1 AND id = $2`,
		tenant.FromContext(ctx).TenantID, run.ID, status, s.now(), processed, counts.done()+counts.Undone+counts.Kept, counts.Updated,
		counts.Skipped, counts.Refused, 100*processed/max(run.Total, 1), counts.Undone, counts.Kept)
	return err
}

// finish closes the import. status is the outcome, or "" to tell it from the
// rows.
func (s *ImportService) finish(ctx context.Context, run ImportRun, status, problem string) error {
	counts, err := s.counts(ctx, run.ID)
	if err != nil {
		return err
	}
	if status == "" {
		status = counts.outcome()
	}
	if err := s.saveProgress(ctx, run, status); err != nil {
		return err
	}
	var row map[string]any
	if err := s.querier(ctx).QueryRow(ctx, `
		UPDATE import_histories
		   SET completed_at = $3::timestamptz, undo_until = $3::timestamptz + $4 * interval '1 day',
		       metadata = CASE WHEN $5 = '' THEN metadata ELSE COALESCE(metadata, '{}'::jsonb) || jsonb_build_object('problem', $5::text) END
		 WHERE tenant_id = $1 AND id = $2
		RETURNING row_to_json(import_histories.*)`, tenant.FromContext(ctx).TenantID, run.ID, s.now(), importUndoDays, problem).Scan(&row); err != nil {
		return err
	}
	if err := announceOutcome(ctx, run, row); err != nil {
		return err
	}
	return s.audit(ctx, run, "import", map[string]any{
		"status": status, "created": counts.Created, "updated": counts.Updated, "skipped": counts.Skipped, "left_out": counts.Refused,
	})
}

// announceOutcome tells the company what became of the import, with the
// figures its history shows. row is the import as it is stored now.
func announceOutcome(ctx context.Context, run ImportRun, row map[string]any) error {
	before := maps.Clone(row)
	before["status"] = run.Status
	return crud.PublishStatusChange(ctx, "ImportHistory", run.ID, before, row)
}

func (c ImportCounts) outcome() string {
	switch {
	case c.Refused == 0:
		return importCompleted
	case c.done()+c.Skipped+c.Kept+c.Undone > 0:
		return importPartial
	}
	return importFailed
}

// noteFailure counts a step that did not work. The import is tried again a few
// times and then stops; the person can start it again, and it goes on.
func (s *ImportService) noteFailure(ctx context.Context, id string, refused bool, cause error) error {
	return s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		run, err := s.load(ctx, id, true)
		if err != nil {
			return err
		}
		if !run.active() {
			return nil
		}
		if !refused && run.attempts+1 < maxAttempts {
			_, err := s.querier(ctx).Exec(ctx, `
				UPDATE import_histories SET attempts = attempts + 1, last_run_at = $3 WHERE tenant_id = $1 AND id = $2`,
				tenant.FromContext(ctx).TenantID, id, s.now())
			return err
		}
		problem := problemOf(refused, cause)
		if run.Status == importUndoing {
			return s.finishUndo(ctx, run, problem)
		}
		return s.finish(ctx, run, importFailed, problem)
	})
}

// problemOf is what the history says about an import that stopped. A rule of the
// company that cannot run is named, as only the company can put it right.
func problemOf(refused bool, cause error) string {
	var known *apperr.AppError
	if !refused && errors.As(cause, &known) {
		named, _ := known.Details.(map[string]any)
		refused = named[rulehooks.RefusedBy] != nil
	}
	if !refused {
		return "The server could not go on. Try again later."
	}
	return truncate(apperr.ClientMessage(cause), 500)
}

func (r ImportRun) active() bool {
	return r.Status == importPending || r.Status == importRunning || r.Status == importUndoing
}

// cleanUp drops imports nobody started and, once the time to undo is over, the
// rows kept for it.
func (s *ImportService) cleanUp(ctx context.Context) {
	bypass := tenant.BypassContext(ctx)
	if _, err := s.db.Exec(bypass, `
		DELETE FROM import_histories WHERE entity IS NOT NULL AND status = 'draft' AND created_at < $1`, s.now().Add(-draftLifetime)); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "imports.drafts_cleanup_failed", logging.ErrorAttr(err))
	}
	if _, err := s.db.Exec(bypass, `
		WITH over AS (
			UPDATE import_histories SET undo_until = NULL
			 WHERE undo_until < $1 AND status NOT IN ('pending', 'in_progress', 'rolling_back') RETURNING id
		)
		DELETE FROM import_rows r USING over WHERE r.import_id = over.id`, s.now()); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "imports.rows_cleanup_failed", logging.ErrorAttr(err))
	}
}
