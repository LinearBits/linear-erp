package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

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

	q := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s) RETURNING id",
		r.table,
		strings.Join(cols, ", "),
		strings.Join(vals, ", "),
	)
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
	q := fmt.Sprintf("SELECT row_to_json(t) FROM %s t WHERE %s LIMIT 1", r.table, where)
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
	q := fmt.Sprintf("UPDATE %s SET raw_payload = $1::jsonb, updated_at = NOW() WHERE %s", r.table, where)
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

func (r *BaseRepository[T]) BulkCreate(ctx context.Context, items []T) error {
	if len(items) == 0 {
		return nil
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

	args := make([]any, 0, len(items)*3) // Approx size
	rows := make([]string, len(items))

	for i, item := range items {
		blob, err := json.Marshal(item)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "db.base.bulk_create.marshal_failed",
				logging.ErrorAttr(err),
				slog.String("table", r.table),
				slog.Int("index", i),
			)
			return err
		}
		var tenantID, companyID string
		blob, tenantID, companyID, err = r.injectScopeIntoModel(ctx, blob)
		if err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "db.base.bulk_create.scope_inject_failed",
				logging.ErrorAttr(err),
				slog.String("table", r.table),
				slog.Int("index", i),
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

	q := fmt.Sprintf("INSERT INTO %s (%s) VALUES %s", r.table, strings.Join(cols, ", "), strings.Join(rows, ", "))
	_, err := Querier(ctx, r.db).Exec(ctx, q, args...)
	if err != nil {
		logging.InfraEvent(
			ctx,
			logging.InfraLevel(err),
			"db.base.bulk_create.failed",
			logging.ErrorAttr(err),
			slog.String("table", r.table),
			slog.Int("count", len(items)),
		)
	}
	return err
}

func (r *BaseRepository[T]) BulkUpdate(ctx context.Context, items []T) error {
	if len(items) == 0 {
		return nil
	}

	return WithTx(ctx, r.db, func(tx pgx.Tx) error {
		batch := &pgx.Batch{}
		baseWhere := "id = (($1::jsonb)->>'id') AND deleted_at IS NULL"
		if r.requiresTenantScope() {
			baseWhere += " AND tenant_id = $2"
		}
		if r.requiresCompanyScope() {
			if r.requiresTenantScope() {
				baseWhere += " AND company_id = $3"
			} else {
				baseWhere += " AND company_id = $2"
			}
		}
		q := fmt.Sprintf("UPDATE %s SET raw_payload = $1::jsonb, updated_at = NOW() WHERE %s", r.table, baseWhere)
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
			args := []any{string(blob)}
			if r.requiresTenantScope() {
				args = append(args, tenantID)
			}
			if r.requiresCompanyScope() {
				args = append(args, companyID)
			}
			batch.Queue(q, args...)
		}

		results := tx.SendBatch(ctx, batch)
		for range items {
			if _, err := results.Exec(); err != nil {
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
