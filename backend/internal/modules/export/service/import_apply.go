package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// importRow is a stored line with what is known about it.
type importRow struct {
	line     int
	data     map[string]any
	status   string
	recordID string
	before   map[string]any
	after    map[string]any
	message  string
	doneAt   time.Time
}

const (
	rowNew      = "new"
	rowToCreate = "to_create"
	rowToUpdate = "to_update"
	rowCreated  = "created"
	rowUpdated  = "updated"
	rowSkipped  = "skipped"
	rowRefused  = "refused"
	rowUndone   = "undone"
	rowKept     = "kept"

	matchPage = 100
)

// nextRows reads the next lines in one of the statuses, from the last line up
// when last is set.
func (s *ImportService) nextRows(ctx context.Context, id string, statuses []string, last bool, limit int) ([]importRow, error) {
	order := "line"
	if last {
		order = "line DESC"
	}
	rows, err := s.querier(ctx).Query(ctx, `
		SELECT line, status, data, COALESCE(record_id, ''), before, after, COALESCE(done_at, created_at) FROM import_rows
		 WHERE tenant_id = $1 AND import_id = $2 AND status = ANY ($3) ORDER BY `+order+` LIMIT $4`,
		tenant.FromContext(ctx).TenantID, id, statuses, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (importRow, error) {
		var r importRow
		err := row.Scan(&r.line, &r.status, &r.data, &r.recordID, &r.before, &r.after, &r.doneAt)
		return r, err
	})
}

// bring puts one line in: it creates the record, updates the one that is already
// there or skips it, as the import says. The outcome is in the row; an error
// means the server failed and nothing is known about the row. tolerant is set
// once the same rows failed before.
func (s *ImportService) bring(ctx context.Context, run ImportRun, row *importRow, tolerant bool) error {
	err := inSavepoint(rulehooks.WithVia(ctx, rulehooks.ViaImport), func(ctx context.Context) error {
		existing, err := s.recordFor(ctx, run, row)
		if err != nil || row.status == rowSkipped {
			return err
		}
		if existing == "" {
			return s.create(ctx, run, row)
		}
		return s.update(ctx, run, row, existing)
	})
	if err == nil {
		return nil
	}
	message, refused := rowRefusal(err, tolerant)
	if !refused {
		return err
	}
	*row = importRow{line: row.line, data: row.data, status: rowRefused, message: message}
	return nil
}

// recordFor finds the record the line is about. It marks the row skipped when
// the line is to be left out.
func (s *ImportService) recordFor(ctx context.Context, run ImportRun, row *importRow) (string, error) {
	value := run.matchValue(row.data)
	if value == "" {
		return "", nil
	}
	found, err := s.liveMatches(ctx, run, value)
	if err != nil {
		return "", err
	}
	switch {
	case len(found) == 0:
		return "", nil
	case run.OnMatch == matchSkip:
		row.status, row.message = rowSkipped, fmt.Sprintf("There is already one with this %s.", run.matchName())
		return "", nil
	case len(found) > 1:
		return "", apperr.Conflict(fmt.Sprintf("There are %d with this %s, so it is not clear which one to update.", len(found), run.matchName()))
	}
	return fmt.Sprint(found[0]["id"]), nil
}

// liveMatches are the records in use whose match field holds value. Archived
// ones are passed over however many there are, as they may fill whole pages.
func (s *ImportService) liveMatches(ctx context.Context, run ImportRun, value string) ([]map[string]any, error) {
	filter := s.authz.ApplyDataScopeToFilters(ctx, run.Entity, map[string]any{run.MatchField: map[string]any{"$ieq": value}})
	var live []map[string]any
	for offset := 0; ; offset += matchPage {
		page, _, err := s.access.ServiceFor(run.Entity).List(ctx, maps.Clone(filter), matchPage, int32(offset))
		if err != nil {
			return nil, err
		}
		for _, r := range page {
			if r["archived"] != true && r["deleted_at"] == nil {
				live = append(live, r)
			}
		}
		if len(page) < matchPage {
			return live, nil
		}
	}
}

// matchValue is what the line has in the column that tells records apart, or ""
// when lines are only added.
func (r ImportRun) matchValue(data map[string]any) string {
	if r.OnMatch == matchAdd || data[r.MatchField] == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(data[r.MatchField]))
}

func (r ImportRun) matchName() string { return strings.ReplaceAll(r.MatchField, "_", " ") }

// create adds the record and keeps what the import wrote, so an undo can tell
// whether somebody has worked on it since.
func (s *ImportService) create(ctx context.Context, run ImportRun, row *importRow) error {
	created, err := s.access.Create(ctx, run.Entity, row.data)
	if err != nil {
		return err
	}
	id := fmt.Sprint(created["id"])
	written, err := s.access.ServiceFor(run.Entity).Get(ctx, id)
	if err != nil {
		return err
	}
	after, stored := map[string]any{}, flat(written)
	for field := range flat(row.data) {
		if value, known := stored[field]; known || isOwnField(field) {
			after[field] = value
		}
	}
	row.after = nested(after)
	row.status, row.recordID = rowCreated, id
	return nil
}

// update writes the fields the file changes and keeps what they were.
func (s *ImportService) update(ctx context.Context, run ImportRun, row *importRow, id string) error {
	service := s.access.ServiceFor(run.Entity)
	existing, err := service.Get(ctx, id)
	if err != nil {
		return err
	}
	data := flat(s.access.Writable(ctx, run.Entity, maps.Clone(row.data), plugincaps.ActionEdit))
	was := flat(existing)
	for field := range data {
		if _, set := was[field]; !set && isOwnField(field) {
			was[field] = nil
		}
	}
	// A field the caller does not see is written whatever it holds: left out
	// when it says the same, it would tell which guess is right.
	shown := flat(s.access.Readable(ctx, run.Entity, nested(was)))
	patch := map[string]any{}
	for field, value := range data {
		current, known := was[field]
		if _, seen := shown[field]; known && (!seen || !sameValue(current, value)) {
			patch[field] = value
		}
	}
	if len(patch) == 0 {
		row.status, row.message = rowSkipped, "It already says the same."
		return nil
	}
	if _, err := s.access.Update(ctx, run.Entity, id, nested(patch)); err != nil {
		return err
	}
	written, err := service.Get(ctx, id)
	if err != nil {
		return err
	}
	is, before, after := flat(written), map[string]any{}, map[string]any{}
	for field := range patch {
		before[field], after[field] = was[field], is[field]
	}
	row.before, row.after = nested(before), nested(after)
	row.status, row.recordID = rowUpdated, id
	return nil
}

// sameValue compares a stored value with one from a file or from an earlier
// read: a price is the same as 9.5 and as "9.50", and an empty field is the same
// as none. Two texts are compared as they are, so 0100 is not 100.
func sameValue(a, b any) bool {
	x, y := plainValue(a), plainValue(b)
	if x == y {
		return true
	}
	_, textA := a.(string)
	_, textB := b.(string)
	if textA && textB {
		return false
	}
	m, errM := decimal.NewFromString(x)
	n, errN := decimal.NewFromString(y)
	return errM == nil && errN == nil && m.Equal(n)
}

func plainValue(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return strings.Trim(string(raw), `"`)
}

// inSavepoint runs fn so that its failure undoes only its own writes, and what
// it leaves for after the commit is dropped with them.
func inSavepoint(ctx context.Context, fn func(context.Context) error) error {
	outer := dbpkg.TxFromContext(ctx)
	if outer == nil {
		return errors.New("import: a row needs a transaction")
	}
	inner, err := outer.Begin(ctx)
	if err != nil {
		return err
	}
	innerCtx, hooks := dbpkg.ContextWithCommitHooks(dbpkg.ContextWithTx(ctx, inner))
	if err := fn(innerCtx); err != nil {
		if rollback := inner.Rollback(ctx); rollback != nil {
			return errors.Join(err, rollback)
		}
		return err
	}
	if err := inner.Commit(ctx); err != nil {
		return err
	}
	if !dbpkg.AfterCommit(ctx, hooks.Run) {
		hooks.Run()
	}
	return nil
}

// rowRefusal tells a line the server will not take from a server that failed.
// When tolerant any answer of the database about the row counts, so one bad line
// does not hold up the others for good.
func rowRefusal(err error, tolerant bool) (string, bool) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code[:2] {
		case "40", "53", "57", "58": // asks for another try, or is about the server
			return "", false
		case "22", "23":
			if normal := apperr.NormalizeDBError(err); normal != nil {
				return truncate(apperr.ClientMessage(normal), 500), true
			}
			return "The database does not accept a value in this line.", true
		}
		if tolerant {
			return "The server could not save this line.", true
		}
		return "", false
	}
	if errors.Is(err, dbpkg.ErrStaleSnapshot) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "", false
	}
	if apperr.IsClientStatus(err) {
		return truncate(apperr.ClientMessage(err), 500), true
	}
	return "", false
}

// saveRows stores what happened to the lines. A line that is in loses the values
// it came with, and one whose record was taken back what the undo needed.
func (s *ImportService) saveRows(ctx context.Context, id string, rows []importRow) error {
	tx := dbpkg.TxFromContext(ctx)
	if tx == nil {
		return errors.New("import: rows are saved in a transaction")
	}
	batch := &pgx.Batch{}
	for _, row := range rows {
		batch.Queue(`
			UPDATE import_rows
			   SET status = $4, record_id = NULLIF($5, ''), message = NULLIF($8, ''),
			       before = CASE WHEN $4 = 'undone' THEN NULL ELSE $6::jsonb END,
			       after = CASE WHEN $4 = 'undone' THEN NULL ELSE $7::jsonb END,
			       data = CASE WHEN $4 IN ('new', 'to_create', 'to_update') THEN data ELSE '{}'::jsonb END,
			       done_at = CASE WHEN $4 IN ('created', 'updated') THEN $9::timestamptz ELSE done_at END
			 WHERE tenant_id = $1 AND import_id = $2 AND line = $3`,
			tenant.FromContext(ctx).TenantID, id, row.line, row.status, row.recordID, row.before, row.after, row.message, s.now())
	}
	return tx.SendBatch(ctx, batch).Close()
}
