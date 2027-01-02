package service

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// undoRefusal is why the caller cannot undo the import, or nil. Taking an
// import back needs the right to delete import records, on top of the rights
// over the records themselves.
func (s *ImportService) undoRefusal(ctx context.Context, run ImportRun) error {
	switch run.Status {
	case importCompleted, importPartial, importFailed, importCancelled, importUndone:
	default:
		return apperr.Conflict("wait until this import has stopped")
	}
	// First, because the job drops the rows, and so the counts, once the time is
	// over.
	if run.UndoUntil == nil || s.now().After(*run.UndoUntil) {
		return apperr.Conflict(fmt.Sprintf("an import can be undone for %d days", importUndoDays))
	}
	if run.Counts.done()+run.Counts.Kept == 0 {
		return apperr.Conflict("this import has nothing to undo")
	}
	return s.mayUndo(ctx, run)
}

func (s *ImportService) mayUndo(ctx context.Context, run ImportRun) error {
	if err := entityaccess.Authorize(ctx, s.authz, "ImportHistory", plugincaps.ActionDelete); err != nil {
		return err
	}
	if err := entityaccess.Authorize(ctx, s.authz, run.Entity, plugincaps.ActionDelete); err != nil {
		return err
	}
	if run.OnMatch != matchUpdate && entitypolicy.DeleteStrategyFor(run.Entity) != entitypolicy.DeleteRejectArchive {
		return nil
	}
	return entityaccess.Authorize(ctx, s.authz, run.Entity, plugincaps.ActionEdit)
}

// Undo hands an import to the job to be taken back. Undoing one that is being
// undone changes nothing. Records that had to stay are tried again.
func (s *ImportService) Undo(ctx context.Context, id string) (ImportRun, error) {
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		run, err := s.load(ctx, id, true)
		if err != nil {
			return err
		}
		if err := s.mayUndo(ctx, run); err != nil {
			return err
		}
		if run.Status == importUndoing {
			return nil
		}
		if run.Counts, err = s.counts(ctx, id); err != nil {
			return err
		}
		if err := s.undoRefusal(ctx, run); err != nil {
			return err
		}
		scope := tenant.FromContext(ctx)
		if _, err := s.querier(ctx).Exec(ctx, `
			UPDATE import_rows SET status = CASE WHEN before IS NULL THEN 'created' ELSE 'updated' END, message = NULL
			 WHERE tenant_id = $1 AND import_id = $2 AND status = 'kept'`, scope.TenantID, id); err != nil {
			return err
		}
		if _, err := s.querier(ctx).Exec(ctx, `
			UPDATE import_histories SET status = 'rolling_back', undone_by_id = $3, attempts = 0, last_run_at = NULL,
			       metadata = metadata - 'problem', updated_at = $4
			 WHERE tenant_id = $1 AND id = $2`, scope.TenantID, id, scope.UserID, s.now()); err != nil {
			return err
		}
		return s.audit(ctx, run, "import_undo", map[string]any{"records": run.Counts.done() + run.Counts.Kept})
	})
	if err != nil {
		return ImportRun{}, err
	}
	return s.Get(ctx, id)
}

// undoNext takes back the next records, the last one first: a later line may
// lean on an earlier one.
func (s *ImportService) undoNext(ctx context.Context, run ImportRun) error {
	if err := s.mayUndo(ctx, run); err != nil {
		return err
	}
	rows, err := s.nextRows(ctx, run.ID, []string{rowCreated, rowUpdated}, true, rowsPerStep)
	if err != nil {
		return err
	}
	var uses []refguard.Use
	var started time.Time
	if err := s.querier(ctx).QueryRow(ctx, `SELECT COALESCE(started_at, created_at) FROM import_histories WHERE tenant_id = $1 AND id = $2`,
		tenant.FromContext(ctx).TenantID, run.ID).Scan(&started); err != nil {
		return err
	}
	if def, ok := entityregistry.Get(run.Entity); ok && len(rows) > 0 {
		if uses, err = refguard.Default().Uses(ctx, s.querier(ctx), def.TableName); err != nil {
			return err
		}
		for _, manifest := range pluginkit.All() {
			for _, made := range manifest.MadeAlong {
				refguard.LeaveOut(uses, made.Table, made.Where)
			}
		}
	}
	for i := range rows {
		if err := s.undoRow(ctx, run, &rows[i], uses, started); err != nil {
			return err
		}
	}
	if err := s.saveRows(ctx, run.ID, rows); err != nil {
		return err
	}
	if len(rows) < rowsPerStep {
		return s.finishUndo(ctx, run, "")
	}
	return s.saveProgress(ctx, run, importUndoing)
}

// undoRow deletes the record a line made, or gives back the values it replaced.
// A record that is used or was changed since stays: an undo takes back the
// import, not the work done after it.
func (s *ImportService) undoRow(ctx context.Context, run ImportRun, row *importRow, uses []refguard.Use, started time.Time) error {
	made := row.status == rowCreated
	var why string
	err := inSavepoint(rulehooks.WithVia(ctx, rulehooks.ViaImport), func(ctx context.Context) error {
		current, err := s.access.ServiceFor(run.Entity).Get(ctx, row.recordID)
		if apperr.HTTPStatus(err) == 404 {
			why = "It was already deleted."
			return nil
		}
		if err != nil {
			return err
		}
		if !stillAs(row.after, current) {
			return apperr.Conflict("It was changed after the import.")
		}
		if !made {
			_, err := s.access.Update(ctx, run.Entity, row.recordID, row.before)
			return err
		}
		used, err := refguard.Used(ctx, s.querier(ctx), uses, row.recordID, started, row.doneAt)
		if err != nil {
			return err
		}
		if used != "" {
			return apperr.Conflict("It is already used (" + strings.ReplaceAll(used, "_", " ") + ").")
		}
		why, err = s.remove(ctx, run.Entity, current)
		return err
	})
	if err == nil {
		row.status, row.message = rowUndone, why
		return nil
	}
	message, refused := rowRefusal(err, run.attempts > 1)
	if !refused {
		return err
	}
	row.status, row.message = rowKept, message
	return nil
}

// remove deletes the record, or archives one of a kind that is never deleted.
func (s *ImportService) remove(ctx context.Context, entity string, record map[string]any) (string, error) {
	id := fmt.Sprint(record["id"])
	if entitypolicy.DeleteStrategyFor(entity) != entitypolicy.DeleteRejectArchive {
		return "", s.access.Delete(ctx, entity, id)
	}
	target := importTargets[entity]
	last := map[string]any{}
	maps.Copy(last, target.close)
	for _, field := range target.codes {
		if plainValue(record[field]) != "" {
			last[field] = "UNDONE-" + id
		}
	}
	for _, field := range target.contacts {
		if plainValue(record[field]) != "" {
			last[field] = nil
		}
	}
	if !s.access.InScopeFor(ctx, entity, record, plugincaps.ActionDelete) {
		return "", apperr.Forbidden("record outside data scope")
	}
	if len(last) > 0 {
		if !s.access.InScopeFor(ctx, entity, record, plugincaps.ActionEdit) {
			return "", apperr.Forbidden("record outside data scope")
		}
		if _, err := s.access.Update(ctx, entity, id, last); err != nil {
			return "", err
		}
	}
	if _, err := s.access.ServiceFor(entity).Archive(ctx, id); err != nil {
		return "", err
	}
	return "Archived: these records are never deleted.", nil
}

func stillAs(after, current map[string]any) bool {
	is := flat(current)
	for field, value := range flat(after) {
		if !sameValue(is[field], value) {
			return false
		}
	}
	return true
}

// finishUndo closes the undo. When no record could be taken back the import is
// what it was.
func (s *ImportService) finishUndo(ctx context.Context, run ImportRun, problem string) error {
	counts, err := s.counts(ctx, run.ID)
	if err != nil {
		return err
	}
	status := importUndone
	if counts.Undone == 0 || counts.done() > 0 {
		status = counts.outcome()
	}
	if err := s.saveProgress(ctx, run, status); err != nil {
		return err
	}
	var row map[string]any
	if err := s.querier(ctx).QueryRow(ctx, `
		UPDATE import_histories
		   SET undone_at = CASE WHEN $3 = 'rolled_back' THEN $4 ELSE undone_at END,
		       metadata = CASE WHEN $5 = '' THEN metadata ELSE COALESCE(metadata, '{}'::jsonb) || jsonb_build_object('problem', $5::text) END
		 WHERE tenant_id = $1 AND id = $2
		RETURNING row_to_json(import_histories.*)`, tenant.FromContext(ctx).TenantID, run.ID, status, s.now(), problem).Scan(&row); err != nil {
		return err
	}
	return announceOutcome(ctx, run, row)
}
