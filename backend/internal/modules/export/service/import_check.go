package service

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/customfields"
	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// rowsPerCheck is how many lines one call tries. The records they touch stay
// locked meanwhile.
const rowsPerCheck = 100

// Check tries the next lines of an import that has not started, exactly as the
// run will, and takes everything back: only what would happen to each line is
// kept. The wizard calls it until no line is left unchecked.
func (s *ImportService) Check(ctx context.Context, id string) (ImportRun, error) {
	var out ImportRun
	err := s.tx.WithTx(ctx, func(ctx context.Context, _ dbpkg.Tx) error {
		run, err := s.lockOwn(ctx, id)
		if err != nil {
			return err
		}
		if run.Status != importDraft {
			return apperr.Conflict("this import has already started")
		}
		rows, err := s.nextRows(ctx, id, []string{rowNew}, false, rowsPerCheck)
		if err != nil {
			return err
		}
		if len(rows) > 0 {
			earlier, err := s.matchedLines(ctx, run)
			if err != nil {
				return err
			}
			if err := s.tryRows(ctx, run, rows, earlier); err != nil {
				return err
			}
			if err := s.saveRows(ctx, id, rows); err != nil {
				return err
			}
		}
		if out, err = s.describe(ctx, run); err != nil {
			return err
		}
		out.Ignored, err = s.ignoredFields(ctx, run)
		return err
	})
	return out, err
}

// matchedLines are the lines already checked, by what tells their records apart.
func (s *ImportService) matchedLines(ctx context.Context, run ImportRun) (map[string]int, error) {
	out := map[string]int{}
	if run.OnMatch == matchAdd {
		return out, nil
	}
	rows, err := s.querier(ctx).Query(ctx, `
		SELECT line, data->>$3 FROM import_rows
		 WHERE tenant_id = $1 AND import_id = $2 AND status IN ('to_create', 'to_update') AND btrim(COALESCE(data->>$3, '')) <> ''`,
		tenant.FromContext(ctx).TenantID, run.ID, run.MatchField)
	if err != nil {
		return nil, err
	}
	var line int
	var value string
	_, err = pgx.ForEachRow(rows, []any{&line, &value}, func() error {
		out[strings.ToLower(strings.TrimSpace(value))] = line
		return nil
	})
	return out, err
}

func (s *ImportService) tryRows(ctx context.Context, run ImportRun, rows []importRow, earlier map[string]int) error {
	trial, err := dbpkg.TxFromContext(ctx).Begin(ctx)
	if err != nil {
		return err
	}
	// Nothing of the trial is committed: its hooks have no transaction to wait
	// for, and are dropped with it.
	trialCtx, _ := dbpkg.ContextWithCommitHooks(dbpkg.ContextWithTx(audit.OnlyCommitted(ctx), trial))
	for i := range rows {
		row := &rows[i]
		key := strings.ToLower(run.matchValue(row.data))
		if line, seen := earlier[key]; key != "" && seen {
			row.status, row.message = rowSkipped, fmt.Sprintf("Line %d has the same %s.", line, run.matchName())
			continue
		}
		if err := s.bring(trialCtx, run, row, true); err != nil {
			_ = trial.Rollback(ctx)
			return err
		}
		switch row.status {
		case rowCreated:
			row.status = rowToCreate
		case rowUpdated:
			row.status, row.message = rowToUpdate, "Changes "+fieldNames(row.after)+"."
		}
		if key != "" && (row.status == rowToCreate || row.status == rowToUpdate) {
			earlier[key] = row.line
		}
		row.recordID, row.before, row.after = "", nil, nil
	}
	return trial.Rollback(ctx)
}

func fieldNames(values map[string]any) string {
	names := make([]string, 0, len(values))
	for field := range flat(values) {
		names = append(names, strings.ReplaceAll(strings.TrimPrefix(field, customfields.Prefix), "_", " "))
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// ignoredFields are the columns of the file the caller may not write: the
// records come in without them.
func (s *ImportService) ignoredFields(ctx context.Context, run ImportRun) ([]string, error) {
	rows, err := s.querier(ctx).Query(ctx, `
		SELECT jsonb_object_keys(data) FROM import_rows WHERE tenant_id = $1 AND import_id = $2
		UNION
		SELECT 'custom_fields.' || jsonb_object_keys(data->'custom_fields') FROM import_rows
		 WHERE tenant_id = $1 AND import_id = $2 AND jsonb_typeof(data->'custom_fields') = 'object'`, tenant.FromContext(ctx).TenantID, run.ID)
	if err != nil {
		return nil, err
	}
	fields, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	sent := make(map[string]any, len(fields))
	fields = slices.DeleteFunc(fields, func(field string) bool { return field == customfields.Column })
	for _, field := range fields {
		sent[field] = ""
	}
	kept := flat(s.access.Writable(ctx, run.Entity, nested(sent), plugincaps.ActionCreate))
	ignored := []string{}
	for _, field := range fields {
		if _, ok := kept[field]; !ok {
			ignored = append(ignored, field)
		}
	}
	slices.Sort(ignored)
	return ignored, nil
}
