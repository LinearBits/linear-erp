package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/refguard"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (r *PostgresEntityRepository) Update(
	ctx context.Context,
	entity string,
	id string,
	payload map[string]any,
) (map[string]any, error) {
	defer TrackQuery(ctx, "Update", entity, time.Now(), "postgres_entity_repository_crud.Update")()

	w, err := r.prepareUpdate(ctx, entity, id, payload)
	if err != nil {
		return nil, err
	}
	if w.sql == "" {
		return r.Get(ctx, entity, w.id)
	}
	return r.guardedUpdate(ctx, w.table, w.id, w.columns, func(ctx context.Context) (map[string]any, error) {
		var raw []byte
		if err := r.querier(ctx).QueryRow(ctx, w.sql, w.args...).Scan(&raw); err != nil {
			return nil, r.updateError(ctx, w, err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			logEntityAttrFailure(ctx, "db.entity.update.unmarshal_failed", "repository.PostgresEntityRepository.Update", "unmarshal", "entity", w.entityKey, err)
			return nil, err
		}
		return out, nil
	})
}

// updateError is what Update reports for an update that failed or found no row.
func (r *PostgresEntityRepository) updateError(ctx context.Context, w *entityWrite, err error) error {
	var pgErr *pgconn.PgError
	if w.entityKey == "userrole" && errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return apperr.Conflict("active role already exists for this user and company")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if w.version != nil {
			// A record that is gone (or out of scope) is not a version
			// conflict: tell the two apart with a scoped read.
			if _, getErr := r.Get(ctx, w.entity, w.id); getErr != nil {
				return getErr
			}
			return apperr.Conflict("this record was changed by someone else; reload it and apply your changes again")
		}
		// The UPDATE RETURNING matched no row: the entity either doesn't exist,
		// was soft-deleted, or belongs to a different tenant/company scope.
		return apperr.NotFound(w.entity, w.id)
	}
	logEntityAttrFailure(ctx, "db.entity.update.failed", "repository.PostgresEntityRepository.Update", "update", "entity", w.entityKey, err)
	return err
}

// prepareUpdate checks payload and builds the update of row id; it has no
// statement when payload leaves nothing to set.
func (r *PostgresEntityRepository) prepareUpdate(ctx context.Context, entity, id string, payload map[string]any) (*entityWrite, error) {
	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return nil, err
	}
	if err := r.rowPolicy().BeforeUpdate(ctx, entityKey, id, payload); err != nil {
		return nil, err
	}
	if err := validatePayloadScopeMatch(entityKey, payload, scope); err != nil {
		return nil, err
	}
	validatedID, err := entityid.ValidateParam("id", id)
	if err != nil {
		return nil, err
	}
	id = validatedID

	table, err := r.resolveTable(entity)
	if err != nil {
		return nil, err
	}
	if err := r.refuseCompanyMove(ctx, table, entityKey, []string{id}, payload); err != nil {
		return nil, err
	}
	if err := refguard.Default().CheckWrite(ctx, r.querier(ctx), table, payload); err != nil {
		return nil, err
	}
	typedrepo.DropPayloadColumns(payload, "id", "tenant_id", "company_id")
	var expectedVersion any
	if v, ok := payload["version"]; ok {
		expectedVersion = v
		delete(payload, "version")
	}
	w := &entityWrite{entity: entity, entityKey: entityKey, table: table, id: id, version: expectedVersion}
	if err := r.checkCustomValues(ctx, entityKey, payload, false); err != nil {
		return nil, err
	}
	if len(payload) == 0 && expectedVersion == nil {
		return w, nil
	}
	r.applyWriteDefaults(ctx, table, entityKey, payload, false)
	unknown, err := r.unknownPayloadColumns(ctx, table, payload)
	if err != nil {
		return nil, err
	}
	if len(unknown) > 0 {
		return nil, apperr.BadRequest(
			fmt.Sprintf("entity %s has no field(s): %s", entity, strings.Join(unknown, ", ")),
		)
	}
	if len(payload) == 0 && expectedVersion == nil {
		return w, nil
	}

	keys := make([]string, 0, len(payload))
	for k := range payload {
		if !safeColumn.MatchString(k) {
			return nil, apperr.BadRequest("unsafe column name: " + k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	assignments := make([]string, 0, len(keys)+1)
	args := make([]any, 0, len(keys)+2)
	for idx, k := range keys {
		assignments = append(assignments, assignColumn(k, idx+1))
		args = append(args, coerceWholeNumber(payload[k]))
	}
	allowSoftRestore := payloadAllowsSoftRestore(payload, keys)
	argIdx := len(args) + 1
	// Every write moves the row's version, not only one that names the
	// version it expects: a domain write checking version would otherwise
	// pass over a generic edit made in between.
	hasVersion, err := r.columnExistsErr(ctx, table, "version")
	if err != nil {
		return nil, err
	}
	if expectedVersion != nil && !hasVersion {
		return nil, apperr.BadRequest(fmt.Sprintf("entity %s keeps no version to compare", entity))
	}
	if hasVersion {
		assignments = append(assignments, "version = version + 1")
	}
	args = append(args, id)
	where := fmt.Sprintf("id = $%d", argIdx)
	if expectedVersion != nil {
		argIdx++
		where += fmt.Sprintf(" AND version = $%d", argIdx)
		args = append(args, expectedVersion)
	}
	where, args = appendScopedEntityWhere(where, args, entityKey, scope, !allowSoftRestore)
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return nil, err
	}
	w.sql = pgkit.FormatSQL(
		"UPDATE %[1]s SET %[2]s WHERE %[3]s RETURNING row_to_json(%[1]s.*)",
		tbl,
		pgkit.LiteralSQL(strings.Join(assignments, ", ")),
		pgkit.LiteralSQL(where),
	).SQL()
	w.args, w.columns = args, keys
	return w, nil
}

// UpdateMany applies the same payload to every id in one statement per chunk.
func (r *PostgresEntityRepository) UpdateMany(
	ctx context.Context,
	entity string,
	ids []string,
	payload map[string]any,
) (int64, error) {
	defer TrackQuery(ctx, "UpdateMany", entity, time.Now(), "postgres_entity_repository_crud.UpdateMany")()

	cleanIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		validatedID, err := entityid.ValidateParam("id", id)
		if err != nil {
			return 0, err
		}
		cleanIDs = append(cleanIDs, validatedID)
	}
	if len(cleanIDs) == 0 || len(payload) == 0 {
		return 0, nil
	}

	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return 0, err
	}
	if err := validatePayloadScopeMatch(entityKey, payload, scope); err != nil {
		return 0, err
	}

	table, err := r.resolveTable(entity)
	if err != nil {
		return 0, err
	}
	if err := r.refuseCompanyMove(ctx, table, entityKey, cleanIDs, payload); err != nil {
		return 0, err
	}
	if err := refguard.Default().CheckWrite(ctx, r.querier(ctx), table, payload); err != nil {
		return 0, err
	}
	patch := make(map[string]any, len(payload))
	for k, v := range payload {
		patch[k] = v
	}
	typedrepo.DropPayloadColumns(patch, "id", "tenant_id", "company_id")
	if err := r.checkCustomValues(ctx, entityKey, patch, false); err != nil {
		return 0, err
	}
	if len(patch) == 0 {
		return 0, nil
	}
	r.applyWriteDefaults(ctx, table, entityKey, patch, false)

	unknown, err := r.unknownPayloadColumns(ctx, table, patch)
	if err != nil {
		return 0, err
	}
	if len(unknown) > 0 {
		return 0, apperr.BadRequest(
			fmt.Sprintf("entity %s has no field(s): %s", entity, strings.Join(unknown, ", ")),
		)
	}
	keys := make([]string, 0, len(patch))
	for k := range patch {
		if !safeColumn.MatchString(k) {
			return 0, apperr.BadRequest("unsafe column name: " + k)
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		return 0, nil
	}

	var updated int64
	chunkSize := pagination.InternalScanBatch
	hasVersion, err := r.columnExistsErr(ctx, table, "version")
	if err != nil {
		return 0, err
	}
	run := func(execCtx context.Context) error {
		for start := 0; start < len(cleanIDs); start += chunkSize {
			end := start + chunkSize
			if end > len(cleanIDs) {
				end = len(cleanIDs)
			}
			chunk := cleanIDs[start:end]
			n, err := r.execUpdateManyChunk(execCtx, table, entityKey, scope, keys, patch, chunk, hasVersion)
			if err != nil {
				return err
			}
			updated += n
		}
		return nil
	}
	if len(cleanIDs) > chunkSize && r.db != nil {
		if err := typedrepo.WithTx(ctx, r.db, func(tx pgx.Tx) error {
			return run(db.ContextWithTx(ctx, tx))
		}); err != nil {
			return 0, err
		}
		return updated, nil
	}
	if err := run(ctx); err != nil {
		return updated, err
	}
	return updated, nil
}

func (r *PostgresEntityRepository) execUpdateManyChunk(
	ctx context.Context,
	table, entityKey string,
	scope tenant.Scope,
	keys []string,
	patch map[string]any,
	ids []string,
	hasVersion bool,
) (int64, error) {
	assignments := make([]string, 0, len(keys)+2)
	args := make([]any, 0, len(keys)+4)
	for _, k := range keys {
		args = append(args, coerceWholeNumber(patch[k]))
		assignments = append(assignments, assignColumn(k, len(args)))
	}
	if hasVersion {
		assignments = append(assignments, "version = version + 1")
	}
	args = append(args, ids)
	where := fmt.Sprintf("id = ANY($%d::text[])", len(args))
	where, args = appendScopedEntityWhere(where, args, entityKey, scope, true)
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return 0, err
	}
	sql := pgkit.FormatSQL("UPDATE %s SET %s WHERE %s", tbl, pgkit.LiteralSQL(strings.Join(assignments, ", ")), pgkit.LiteralSQL(where)).SQL()
	tag, err := r.querier(ctx).Exec(ctx, sql, args...)
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.update_many.failed", "repository.PostgresEntityRepository.UpdateMany", "update_many", "entity", entityKey, err)
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// injectGlobalEntityTenantOnCreate forces tenant_id for tenant-scoped creates of global entities
// (e.g. cashtransactionreason) so tenant-owned rows are never written with tenant_id IS NULL.
func (r *PostgresEntityRepository) injectGlobalEntityTenantOnCreate(
	ctx context.Context,
	table string,
	entityKey string,
	payload map[string]any,
	scope tenant.Scope,
) {
	if shouldStampGlobalEntityTenant(entityKey, scope, r.tableHasColumn(ctx, table, "tenant_id")) {
		payload["tenant_id"] = scope.TenantID
	}
}

// errCompanyMove refuses a generic update that would move a product or
// variant to another company: the catalog's product move (bulk update) does
// that, after checking the product has no stock or records in its company.
var errCompanyMove = apperr.Conflict("a product changes company only through the product move, which first checks its stock and records")

// refuseCompanyMove refuses a payload whose company_id differs from the
// stored company of any of ids the caller may update, for the entities only a
// dedicated move may take to another company. Other entities never change
// company here: their company_id is dropped from the update.
func (r *PostgresEntityRepository) refuseCompanyMove(ctx context.Context, table, entityKey string, ids []string, payload map[string]any) error {
	if !companyMovesOnlyThroughMove(entityKey) {
		return nil
	}
	companyID := strings.TrimSpace(asString(payload["company_id"]))
	if companyID == "" || len(ids) == 0 {
		return nil
	}
	where, args := appendScopedEntityWhere("id = ANY($1::text[]) AND company_id IS DISTINCT FROM $2",
		[]any{ids, companyID}, entityKey, tenant.FromContext(ctx), false)
	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return err
	}
	var moving bool
	err = r.querier(ctx).QueryRow(ctx,
		pgkit.FormatSQL(`SELECT EXISTS (SELECT 1 FROM %s WHERE %s)`, tbl, pgkit.LiteralSQL(where)).SQL(), args...,
	).Scan(&moving)
	if err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "db.entity.company_move_check_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "repository.PostgresEntityRepository.refuseCompanyMove"),
			slog.String(logging.FieldFailureStep, "query"),
			slog.String("entity", entityKey),
		)
		return err
	}
	if moving {
		return errCompanyMove
	}
	return nil
}

func (r *PostgresEntityRepository) Delete(ctx context.Context, entity string, id string) (bool, error) {
	defer TrackQuery(ctx, "Delete", entity, time.Now(), "postgres_entity_repository_crud.Delete")()

	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateWriteScope(entityKey, scope); err != nil {
		return false, err
	}
	if err := r.rowPolicy().BeforeDelete(ctx, entityKey, id); err != nil {
		return false, err
	}
	table, err := r.resolveTable(entity)
	if err != nil {
		return false, err
	}
	where, args, err := buildIDScopeWhere(entityKey, id, scope, scopeWhereOpts{})
	if err != nil {
		return false, err
	}

	// Enforce lifecycle policy at this single chokepoint so voidable transactional
	// records (sales, invoices, journals, payments, POs) and archive-only entities
	// are never silently hard-deleted by the generic delete path.
	store := typedrepo.NewEntityStore(r.db, table, typedrepo.EntityScopePolicy{})
	var rowsAffected int64
	switch entitypolicy.DeleteStrategyFor(entityKey) {
	case entitypolicy.DeleteRejectVoid:
		return false, apperr.Conflict(fmt.Sprintf("%s is a transactional record and must be voided, not deleted", entityKey))
	case entitypolicy.DeleteRejectArchive:
		return false, apperr.Conflict(fmt.Sprintf("%s must be archived, not deleted", entityKey))
	case entitypolicy.DeleteSoft:
		rowsAffected, err = store.SoftDeleteWhere(ctx, where, args)
	default: // DeleteHard
		if err = refguard.Default().BeforeHardDelete(ctx, r.querier(ctx), table, id); err != nil {
			return false, err
		}
		rowsAffected, err = store.HardDeleteWhere(ctx, where, args)
	}
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.delete.failed", "repository.PostgresEntityRepository.Delete", "exec", "entity", entityKey, err)
		return false, err
	}
	return rowsAffected > 0, nil
}

// HardDelete permanently removes a record from the database. This is intended
// for admin cleanup of soft-deleted records and should not be used in normal
// application flows. Only platform_admin is allowed to perform hard deletes.
// Tenant/company scope is enforced even for platform_admin.
