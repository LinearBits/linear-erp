package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// hardDeleteProtected lists entities that must never be permanently removed
// even by platform_admin. These contain audit, identity, and governance data.
var hardDeleteProtected = map[string]bool{
	"tenant": true, "user": true, "userrole": true,
	"auditlog": true, "eventoutbox": true,
}

func (r *PostgresEntityRepository) Archive(
	ctx context.Context,
	entity string,
	id string,
	reason string,
) (map[string]any, error) {
	defer TrackQuery(ctx, "Archive", entity, time.Now(), "postgres_entity_repository_crud.Archive")()

	entityKey := normalizeEntityKey(entity)
	if !entitypolicy.IsArchivable(entityKey) {
		return nil, apperr.Conflict(fmt.Sprintf("%s does not support archiving", entityKey))
	}
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return nil, err
	}
	if err := r.rowPolicy().BeforeUpdate(ctx, entityKey, id, map[string]any{"archived": true}); err != nil {
		return nil, err
	}
	table, err := r.resolveTable(entity)
	if err != nil {
		return nil, err
	}
	where, args, err := buildIDScopeWhere(entityKey, id, scope, scopeWhereOpts{})
	if err != nil {
		return nil, err
	}
	sets := []string{"archived = TRUE", "archived_at = NOW()", "updated_at = NOW()"}
	if scope.UserID != "" {
		hasArchivedBy, err := r.columnExistsErr(ctx, table, "archived_by_id")
		if err != nil {
			return nil, err
		}
		if hasArchivedBy {
			args = append(args, scope.UserID)
			sets = append(sets, fmt.Sprintf("archived_by_id = $%d", len(args)))
		}
	}
	hasArchiveReason, err := r.columnExistsErr(ctx, table, "archive_reason")
	if err != nil {
		return nil, err
	}
	if hasArchiveReason {
		args = append(args, reason)
		sets = append(sets, fmt.Sprintf("archive_reason = $%d", len(args)))
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	sql := pgkit.FormatSQL(
		"UPDATE %[1]s SET %[2]s WHERE %[3]s RETURNING row_to_json(%[1]s.*)",
		tbl,
		pgkit.LiteralSQL(strings.Join(sets, ", ")),
		pgkit.LiteralSQL(where),
	).SQL()
	out, err := scanSingleEntityRowJSON(entityKey, r.querier(ctx).QueryRow(ctx, sql, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound(entity, id)
		}
		logEntityAttrFailure(ctx, "db.entity.archive.failed", "repository.PostgresEntityRepository.Archive", "update", "entity", entityKey, err)
		return nil, err
	}
	return out, nil
}

func (r *PostgresEntityRepository) Restore(ctx context.Context, entity string, id string) (map[string]any, error) {
	defer TrackQuery(ctx, "Restore", entity, time.Now(), "postgres_entity_repository_crud.Restore")()

	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return nil, err
	}
	if err := r.rowPolicy().BeforeUpdate(ctx, entityKey, id, map[string]any{"archived": false}); err != nil {
		return nil, err
	}
	table, err := r.resolveTable(entity)
	if err != nil {
		return nil, err
	}
	where, args, err := buildIDScopeWhere(entityKey, id, scope, scopeWhereOpts{
		SkipSoftDeleteGuard:      true,
		IncludeArchivedOrDeleted: true,
	})
	if err != nil {
		return nil, err
	}
	sets := []string{"archived = FALSE", "archived_at = NULL", "updated_at = NOW()"}
	for _, column := range []string{"deleted_at", "archived_by_id", "archive_reason"} {
		exists, err := r.columnExistsErr(ctx, table, column)
		if err != nil {
			return nil, err
		}
		if exists {
			sets = append(sets, column+" = NULL")
		}
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	sql := pgkit.FormatSQL(
		"UPDATE %[1]s SET %[2]s WHERE %[3]s RETURNING row_to_json(%[1]s.*)",
		tbl,
		pgkit.LiteralSQL(strings.Join(sets, ", ")),
		pgkit.LiteralSQL(where),
	).SQL()
	out, err := scanSingleEntityRowJSON(entityKey, r.querier(ctx).QueryRow(ctx, sql, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound(entity, id)
		}
		logEntityAttrFailure(ctx, "db.entity.restore.failed", "repository.PostgresEntityRepository.Restore", "update", "entity", entityKey, err)
		return nil, err
	}
	return out, nil
}

func (r *PostgresEntityRepository) Void(
	ctx context.Context,
	entity string,
	id string,
	reason string,
) (map[string]any, error) {
	defer TrackQuery(ctx, "Void", entity, time.Now(), "postgres_entity_repository_crud.Void")()

	entityKey := normalizeEntityKey(entity)
	if !entitypolicy.IsVoidable(entityKey) {
		return nil, apperr.Conflict(fmt.Sprintf("%s does not support voiding", entityKey))
	}
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return nil, err
	}
	if err := r.rowPolicy().BeforeUpdate(ctx, entityKey, id, map[string]any{"status": "voided"}); err != nil {
		return nil, err
	}
	table, err := r.resolveTable(entity)
	if err != nil {
		return nil, err
	}
	where, args, err := buildIDScopeWhere(entityKey, id, scope, scopeWhereOpts{})
	if err != nil {
		return nil, err
	}
	sets := make([]string, 0, 6)
	hasStatus, err := r.columnExistsErr(ctx, table, "status")
	if err != nil {
		return nil, err
	}
	if hasStatus {
		sets = append(sets, "status = 'voided'")
	}
	hasVoided, err := r.columnExistsErr(ctx, table, "voided")
	if err != nil {
		return nil, err
	}
	if hasVoided {
		sets = append(sets, "voided = TRUE")
	}
	sets = append(sets, "voided_at = NOW()", "updated_at = NOW()")
	if scope.UserID != "" {
		hasVoidedBy, err := r.columnExistsErr(ctx, table, "voided_by_id")
		if err != nil {
			return nil, err
		}
		if hasVoidedBy {
			args = append(args, scope.UserID)
			sets = append(sets, fmt.Sprintf("voided_by_id = $%d", len(args)))
		}
	}
	hasVoidReason, err := r.columnExistsErr(ctx, table, "void_reason")
	if err != nil {
		return nil, err
	}
	if hasVoidReason {
		args = append(args, reason)
		sets = append(sets, fmt.Sprintf("void_reason = $%d", len(args)))
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	sql := pgkit.FormatSQL(
		"UPDATE %[1]s SET %[2]s WHERE %[3]s RETURNING row_to_json(%[1]s.*)",
		tbl,
		pgkit.LiteralSQL(strings.Join(sets, ", ")),
		pgkit.LiteralSQL(where),
	).SQL()
	out, err := scanSingleEntityRowJSON(entityKey, r.querier(ctx).QueryRow(ctx, sql, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.NotFound(entity, id)
		}
		logEntityAttrFailure(ctx, "db.entity.void.failed", "repository.PostgresEntityRepository.Void", "update", "entity", entityKey, err)
		return nil, err
	}
	return out, nil
}

func (r *PostgresEntityRepository) HardDelete(ctx context.Context, entity string, id string) (bool, error) {
	defer TrackQuery(ctx, "HardDelete", entity, time.Now(), "postgres_entity_repository_crud.HardDelete")()

	scope := tenant.FromContext(ctx)
	if scope.Role != "platform_admin" {
		return false, apperr.Forbidden("hard delete requires platform_admin role")
	}
	entityKey := normalizeEntityKey(entity)
	if hardDeleteProtected[entityKey] {
		return false, apperr.Forbidden(fmt.Sprintf("hard delete is prohibited for %s entities", entity))
	}

	table, err := r.resolveTable(entity)
	if err != nil {
		return false, err
	}
	// HardDelete skips soft-delete guard — it's explicitly meant to remove any row.
	where, args, err := buildIDScopeWhere(entityKey, id, scope, scopeWhereOpts{SkipSoftDeleteGuard: true})
	if err != nil {
		return false, err
	}
	if err := refguard.Default().BeforeHardDelete(ctx, r.querier(ctx), table, id); err != nil {
		return false, err
	}
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return false, err
	}
	sql := pgkit.FormatSQL("DELETE FROM %s WHERE %s", tbl, pgkit.LiteralSQL(where)).SQL()
	tag, err := r.querier(ctx).Exec(ctx, sql, args...)
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.hard_delete.failed", "repository.PostgresEntityRepository.HardDelete", "exec", "entity", entityKey, err)
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
