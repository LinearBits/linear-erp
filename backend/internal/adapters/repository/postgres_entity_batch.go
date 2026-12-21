package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var _ plugincaps.EntityBatcher = (*PostgresEntityRepository)(nil)

// batchedRead is an EntityRead ready to run, with what to do with its rows.
type batchedRead struct {
	sql  string
	args []any
	scan func(pgx.BatchResults) (plugincaps.EntityReadResult, error)
}

// ReadEach implements plugincaps.EntityBatcher. PostgreSQL runs the statements
// one after another on the caller's transaction, each with the locks and the
// snapshot it would have on its own. Outside a transaction it reads one by one.
func (r *PostgresEntityRepository) ReadEach(ctx context.Context, reads []plugincaps.EntityRead) ([]plugincaps.EntityReadResult, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil || len(reads) < 2 {
		return plugincaps.ReadOneByOne(ctx, r, reads)
	}
	defer TrackQuery(ctx, "ReadEach", reads[0].Entity, time.Now(), "postgres_entity_batch.ReadEach")()
	ctx, cancel := withBatchReadTimeout(ctx, reads)
	defer cancel()

	batch := &pgx.Batch{}
	prepared := make([]batchedRead, len(reads))
	timeoutSet := false
	for i, read := range reads {
		next, err := r.prepareRead(ctx, read)
		if err != nil {
			return nil, err
		}
		if read.Lock && !timeoutSet {
			timeoutSet = true
			batch.Queue(forUpdateLockTimeoutSQL(defaultForUpdateLockTimeout))
			scan := next.scan
			next.scan = func(results pgx.BatchResults) (plugincaps.EntityReadResult, error) {
				if _, err := results.Exec(); err != nil {
					return plugincaps.EntityReadResult{}, lockTimeoutError(ctx, err)
				}
				return scan(results)
			}
		}
		batch.Queue(next.sql, next.args...)
		prepared[i] = next
	}

	results := tx.SendBatch(ctx, batch)
	out := make([]plugincaps.EntityReadResult, len(reads))
	for i := range prepared {
		var err error
		if out[i], err = prepared[i].scan(results); err != nil {
			_ = results.Close()
			return nil, err
		}
	}
	return out, results.Close()
}

// withBatchReadTimeout gives reads the time limit Get and List run under. A
// batch that waits for row locks has only the lock timeout, as ListForUpdate.
func withBatchReadTimeout(ctx context.Context, reads []plugincaps.EntityRead) (context.Context, context.CancelFunc) {
	if slices.ContainsFunc(reads, func(read plugincaps.EntityRead) bool { return read.Lock }) {
		return ctx, func() {}
	}
	return withListQueryTimeout(ctx)
}

func (r *PostgresEntityRepository) prepareRead(ctx context.Context, read plugincaps.EntityRead) (batchedRead, error) {
	entity := read.Entity
	switch {
	case read.ID != "":
		sql, args, err := r.prepareGet(ctx, entity, read.ID)
		return batchedRead{sql: sql, args: args, scan: func(results pgx.BatchResults) (plugincaps.EntityReadResult, error) {
			row, err := gotRow(ctx, entity, read.ID, results.QueryRow())
			if apperr.IsNotFound(err) {
				return plugincaps.EntityReadResult{}, nil
			}
			if err != nil {
				return plugincaps.EntityReadResult{}, err
			}
			return plugincaps.EntityReadResult{Rows: []map[string]any{row}}, nil
		}}, err
	case read.Sum != "":
		sql, args, err := r.prepareSum(ctx, entity, read.Sum, read.Filters)
		return batchedRead{sql: sql, args: args, scan: func(results pgx.BatchResults) (plugincaps.EntityReadResult, error) {
			sum, err := scanSum(ctx, entity, results.QueryRow())
			return plugincaps.EntityReadResult{Sum: sum}, err
		}}, err
	}

	validate, eventPrefix := validateReadScope, "db.entity.list"
	if read.Lock {
		validate, eventPrefix = validateWriteScope, "db.entity.list_for_update"
	}
	if err := validate(normalizeEntityKey(entity), tenant.FromContext(ctx)); err != nil {
		return batchedRead{}, err
	}
	filters := normalizeAndScopeEntityFilters(ctx, entity, read.Filters)
	list, err := r.prepareList(ctx, entity, filters, read.Limit, 0, read.Lock, false)
	if err != nil {
		return batchedRead{}, err
	}
	list.opts.IncludeTotal = false
	sql, err := list.store.ListSQL(list.opts)
	return batchedRead{sql: sql, args: list.opts.Args, scan: func(results pgx.BatchResults) (plugincaps.EntityReadResult, error) {
		rows, err := results.Query()
		if err != nil {
			logEntityAttrFailure(ctx, eventPrefix+".query_failed", "repository.PostgresEntityRepository.ReadEach", "query", "entity", entity, err)
			return plugincaps.EntityReadResult{}, err
		}
		defer rows.Close()
		found, err := scanJSONRows(ctx, rows, list.opts.InitialCapHint, entity, "repository.PostgresEntityRepository.ReadEach", eventPrefix,
			func(raw *[]byte) error { return rows.Scan(raw) })
		return plugincaps.EntityReadResult{Rows: found}, err
	}}, err
}

// WriteEach implements plugincaps.EntityBatcher. A write whose checks read what
// an earlier one may have written is made on its own, and so are all of them
// outside a transaction.
func (r *PostgresEntityRepository) WriteEach(ctx context.Context, writes []plugincaps.EntityWrite) (int, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil || len(writes) < 2 {
		return plugincaps.WriteOneByOne(ctx, r, writes)
	}
	for _, write := range writes {
		if ok, err := r.batchesWrite(ctx, write); err != nil {
			return 0, err
		} else if !ok {
			return plugincaps.WriteOneByOne(ctx, r, writes)
		}
	}
	defer TrackQuery(ctx, "WriteEach", writes[0].Entity, time.Now(), "postgres_entity_batch.WriteEach")()

	batch := &pgx.Batch{}
	prepared := make([]*entityWrite, len(writes))
	for i, write := range writes {
		var err error
		if write.ID == "" {
			prepared[i], err = r.prepareCreate(ctx, write.Entity, write.Payload)
		} else {
			prepared[i], err = r.prepareUpdate(ctx, write.Entity, write.ID, write.Payload)
		}
		if err == nil && prepared[i].sql == "" {
			err = fmt.Errorf("update of %s %s sets nothing", write.Entity, write.ID)
		}
		if err != nil {
			return i, err
		}
		batch.Queue(prepared[i].sql, prepared[i].args...)
	}

	results := tx.SendBatch(ctx, batch)
	for i, w := range prepared {
		var row json.RawMessage
		if err := results.QueryRow().Scan(&row); err != nil {
			// The transaction's connection is free again before the error is told.
			_ = results.Close()
			if w.id == "" {
				return i, w.createError(ctx, err)
			}
			return i, r.updateError(ctx, w, err)
		}
	}
	return len(writes), results.Close()
}

// batchesWrite reports whether write may share a round trip: its checks look
// only at the payload. The entities with rules about stored rows, a table with
// decoupled foreign keys (refguard reads around the write) and an update that
// expects a version do not.
func (r *PostgresEntityRepository) batchesWrite(ctx context.Context, write plugincaps.EntityWrite) (bool, error) {
	switch normalizeEntityKey(write.Entity) {
	case "stocklevel", "stockmovement":
	default:
		return false, nil
	}
	if _, versioned := write.Payload["version"]; versioned {
		return false, nil
	}
	table, err := r.resolveTable(write.Entity)
	if err != nil {
		return false, err
	}
	guard := refguard.Default()
	if guarded, err := guard.Guards(ctx, table); err != nil || guarded {
		return false, err
	}
	if write.ID == "" {
		return true, nil
	}
	referenced, err := guard.ReferencedColumns(ctx, table)
	if err != nil {
		return false, err
	}
	for column := range write.Payload {
		if !strings.EqualFold(column, "id") && slices.Contains(referenced, column) {
			return false, nil
		}
	}
	return true, nil
}
