package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (r *BaseRepository[T]) logTableError(ctx context.Context, event string, err error) error {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String("table", r.table),
	)
	return err
}

func (r *BaseRepository[T]) Create(ctx context.Context, model *T) error {
	blob, err := json.Marshal(model)
	if err != nil {
		return r.logTableError(ctx, "db.base.create.marshal_failed", err)
	}

	blob, tenantID, companyID, err := r.injectScopeIntoModel(ctx, blob)
	if err != nil {
		return r.logTableError(ctx, "db.base.create.scope_inject_failed", err)
	}

	cols := []string{"id", "raw_payload"}
	vals := []string{"(($1::jsonb)->>'id')", "$1::jsonb"}
	args := []any{string(blob)}

	if r.requiresTenantScope() {
		cols = append(cols, "tenant_id")
		args = append(args, tenantID)
		vals = append(vals, fmt.Sprintf("$%d", len(args)))
	}
	if r.requiresCompanyScope() {
		cols = append(cols, "company_id")
		args = append(args, companyID)
		vals = append(vals, fmt.Sprintf("$%d", len(args)))
	}

	tbl, err := pgkit.QuoteTableRef(r.table)
	if err != nil {
		return r.logTableError(ctx, "db.base.create.invalid_table", err)
	}
	q := pgkit.FormatSQL(
		"INSERT INTO %s (%s) VALUES (%s) RETURNING id",
		tbl,
		pgkit.LiteralSQL(strings.Join(cols, ", ")),
		pgkit.LiteralSQL(strings.Join(vals, ", ")),
	).SQL()
	var id string
	err = Querier(ctx, r.db).QueryRow(ctx, q, args...).Scan(&id)
	if err != nil {
		logging.InfraEvent(
			ctx,
			logging.InfraLevel(err),
			"db.base.create.failed",
			logging.ErrorAttr(err),
			slog.String("table", r.table),
		)
	}
	return err
}

func (r *BaseRepository[T]) GetByID(ctx context.Context, tenantID, companyID, id string) (*T, error) {
	ctx = db.ReadCtxForPool(ctx, r.db)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	id, err := entityid.ValidateParam("id", id)
	if err != nil {
		return nil, err
	}
	where := "id = $1 AND deleted_at IS NULL"
	args := []any{id}
	if r.pinsTenant(tenantID) {
		args = append(args, tenantID)
		where += fmt.Sprintf(" AND tenant_id = $%d", len(args))
	}
	if r.requiresCompanyScope() {
		args = append(args, companyID)
		where += fmt.Sprintf(" AND company_id = $%d", len(args))
	}
	tbl, err := pgkit.QuoteTableRef(r.table)
	if err != nil {
		return nil, err
	}
	q := pgkit.FormatSQL("SELECT row_to_json(t) FROM %s t WHERE %s LIMIT 1", tbl, pgkit.LiteralSQL(where)).SQL()
	var raw []byte
	if err := Querier(ctx, r.db).QueryRow(ctx, q, args...).Scan(&raw); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			logging.InfraEvent(
				ctx,
				logging.InfraLevel(err),
				"db.base.get_by_id.failed",
				logging.ErrorAttr(err),
				slog.String("table", r.table),
				slog.String("id", id),
			)
		}
		return nil, err
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "db.base.get_by_id.unmarshal_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "postgres.BaseRepository.GetByID"),
			slog.String(logging.FieldFailureStep, "unmarshal"),
			slog.String("table", r.table),
			slog.String("id", id),
		)
		return nil, err
	}
	return &out, nil
}

func (r *BaseRepository[T]) Update(ctx context.Context, model *T) error {
	blob, err := json.Marshal(model)
	if err != nil {
		return r.logTableError(ctx, "db.base.update.marshal_failed", err)
	}

	blob, tenantID, companyID, err := r.injectScopeIntoModel(ctx, blob)
	if err != nil {
		return r.logTableError(ctx, "db.base.update.scope_inject_failed", err)
	}
	where := "id = (($1::jsonb)->>'id') AND deleted_at IS NULL"
	args := []any{string(blob)}
	if r.pinsTenant(tenantID) {
		args = append(args, tenantID)
		where += fmt.Sprintf(" AND tenant_id = $%d", len(args))
	}
	if r.requiresCompanyScope() {
		args = append(args, companyID)
		where += fmt.Sprintf(" AND company_id = $%d", len(args))
	}
	tbl, err := pgkit.QuoteTableRef(r.table)
	if err != nil {
		return r.logTableError(ctx, "db.base.update.invalid_table", err)
	}
	q := pgkit.FormatSQL("UPDATE %s SET raw_payload = $1::jsonb, updated_at = NOW() WHERE %s", tbl, pgkit.LiteralSQL(where)).SQL()
	res, err := Querier(ctx, r.db).Exec(ctx, q, args...)
	if err != nil {
		logging.InfraEvent(
			ctx,
			logging.InfraLevel(err),
			"db.base.update.failed",
			logging.ErrorAttr(err),
			slog.String("table", r.table),
		)
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *BaseRepository[T]) Delete(ctx context.Context, tenantID, companyID, id string) error {
	rowsAffected, err := r.entityStore().SoftDelete(ctx, tenantID, companyID, id)
	if err != nil {
		logging.InfraEvent(
			ctx,
			logging.InfraLevel(err),
			"db.base.delete.failed",
			logging.ErrorAttr(err),
			slog.String("table", r.table),
			slog.String("id", id),
		)
		return err
	}
	if rowsAffected == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

const maxBulkInsertParams = 60000

func (r *BaseRepository[T]) BulkCreate(ctx context.Context, items []T) error {
	if len(items) == 0 {
		return nil
	}
	tbl, err := pgkit.QuoteTableRef(r.table)
	if err != nil {
		return err
	}

	cols := []string{"id", "raw_payload"}
	hasTenant := r.requiresTenantScope()
	hasCompany := r.requiresCompanyScope()
	if hasTenant {
		cols = append(cols, "tenant_id")
	}
	if hasCompany {
		cols = append(cols, "company_id")
	}
	paramsPerRow := 1
	if hasTenant {
		paramsPerRow++
	}
	if hasCompany {
		paramsPerRow++
	}
	chunkSize := max(1, maxBulkInsertParams/paramsPerRow)
	colFrag := pgkit.LiteralSQL(strings.Join(cols, ", "))

	execChunk := func(execCtx context.Context, q db.DBTX, chunk []T, offset int) error {
		args := make([]any, 0, len(chunk)*paramsPerRow)
		rows := make([]string, len(chunk))
		for i, item := range chunk {
			blob, err := json.Marshal(item)
			if err != nil {
				logging.InfraEvent(
					execCtx, slog.LevelError, "db.base.bulk_create.marshal_failed",
					logging.ErrorAttr(err),
					slog.String("table", r.table),
					slog.Int("index", offset+i),
				)
				return err
			}
			var tenantID, companyID string
			blob, tenantID, companyID, err = r.injectScopeIntoModel(execCtx, blob)
			if err != nil {
				logging.InfraEvent(
					execCtx, slog.LevelError, "db.base.bulk_create.scope_inject_failed",
					logging.ErrorAttr(err),
					slog.String("table", r.table),
					slog.Int("index", offset+i),
				)
				return err
			}

			rowVals := []string{
				fmt.Sprintf("((($%d::jsonb)->>'id'))", len(args)+1),
				fmt.Sprintf("$%d::jsonb", len(args)+1),
			}
			args = append(args, string(blob))
			if hasTenant {
				args = append(args, tenantID)
				rowVals = append(rowVals, fmt.Sprintf("$%d", len(args)))
			}
			if hasCompany {
				args = append(args, companyID)
				rowVals = append(rowVals, fmt.Sprintf("$%d", len(args)))
			}
			rows[i] = fmt.Sprintf("(%s)", strings.Join(rowVals, ", "))
		}
		stmt := pgkit.FormatSQL("INSERT INTO %s (%s) VALUES %s", tbl, colFrag, pgkit.LiteralSQL(strings.Join(rows, ", "))).SQL()
		if _, err := q.Exec(execCtx, stmt, args...); err != nil {
			logging.InfraEvent(
				execCtx,
				logging.InfraLevel(err),
				"db.base.bulk_create.failed",
				logging.ErrorAttr(err),
				slog.String("table", r.table),
				slog.Int("count", len(chunk)),
			)
			return err
		}
		return nil
	}

	if len(items) <= chunkSize {
		return execChunk(ctx, Querier(ctx, r.db), items, 0)
	}
	return WithTx(ctx, r.db, func(tx pgx.Tx) error {
		for start := 0; start < len(items); start += chunkSize {
			end := min(start+chunkSize, len(items))
			if err := execChunk(ctx, tx, items[start:end], start); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *BaseRepository[T]) BulkUpdate(ctx context.Context, items []T) error {
	if len(items) == 0 {
		return nil
	}
	tbl, err := pgkit.QuoteTableRef(r.table)
	if err != nil {
		return err
	}

	return WithTx(ctx, r.db, func(tx pgx.Tx) error {
		batch := &pgx.Batch{}
		for i := range items {
			blob, err := json.Marshal(items[i])
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelError, "db.base.bulk_update.marshal_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "postgres.BaseRepository.BulkUpdate"),
					slog.String(logging.FieldFailureStep, "marshal"),
					slog.String("table", r.table),
					slog.Int("index", i),
				)
				return err
			}
			var tenantID, companyID string
			blob, tenantID, companyID, err = r.injectScopeIntoModel(ctx, blob)
			if err != nil {
				logging.InfraEvent(
					ctx, slog.LevelError, "db.base.bulk_update.scope_inject_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "postgres.BaseRepository.BulkUpdate"),
					slog.String(logging.FieldFailureStep, "scope_inject"),
					slog.String("table", r.table),
					slog.Int("index", i),
				)
				return err
			}
			where := "id = (($1::jsonb)->>'id') AND deleted_at IS NULL"
			args := []any{string(blob)}
			if r.pinsTenant(tenantID) {
				args = append(args, tenantID)
				where += fmt.Sprintf(" AND tenant_id = $%d", len(args))
			}
			if r.requiresCompanyScope() {
				args = append(args, companyID)
				where += fmt.Sprintf(" AND company_id = $%d", len(args))
			}
			q := pgkit.FormatSQL("UPDATE %s SET raw_payload = $1::jsonb, updated_at = NOW() WHERE %s", tbl, pgkit.LiteralSQL(where)).SQL()
			batch.Queue(q, args...)
		}

		results := tx.SendBatch(ctx, batch)
		for range items {
			tag, err := results.Exec()
			if err != nil {
				results.Close() // #nosec G104
				logging.InfraEvent(
					ctx,
					logging.InfraLevel(err),
					"db.base.bulk_update.exec_failed",
					logging.ErrorAttr(err),
					slog.String(logging.FieldFailureLocation, "postgres.BaseRepository.BulkUpdate"),
					slog.String(logging.FieldFailureStep, "batch_exec"),
					slog.String("table", r.table),
					slog.Int("count", len(items)),
				)
				return err
			}
			if tag.RowsAffected() == 0 {
				results.Close() // #nosec G104
				return pgx.ErrNoRows
			}
		}
		if err := results.Close(); err != nil {
			logging.InfraEvent(
				ctx,
				logging.InfraLevel(err),
				"db.base.bulk_update.failed",
				logging.ErrorAttr(err),
				slog.String("table", r.table),
				slog.Int("count", len(items)),
			)
			return err
		}

		return nil
	})
}
