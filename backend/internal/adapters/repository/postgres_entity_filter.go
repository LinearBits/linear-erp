package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-bits/shared/pgkit"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/sqlbuilder"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/spec"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// maxGroupCardinality hard-caps how many distinct group keys a single grouped
// page may load. Without it a high-cardinality GROUP BY column would pull every
// distinct value into result.GroupOrder and then back into a single ANY($n)
// array, blowing up memory and the follow-up data query. The grouped query is
// already ORDER BY grp ASC, so capping is deterministic.
var maxGroupCardinality int32 = 500

// allowedGroupByFields is the allowlist for GROUP BY keys that are not real
// table columns and are read from metadata or raw_payload. A safe identifier
// that exists as a table column is allowed without this map.
var allowedGroupByFields = map[string]bool{
	"tenant_id": true, "company_id": true, "status": true,
	"type": true, "category": true, "date": true, "month": true, "year": true,
	"customer_id": true, "product_id": true, "user_id": true,
	"shipping_city": true, "city": true, "country": true,
	"created_at": true, "updated_at": true, "assigned_to": true,
	"priority": true, "stage": true, "source": true,
	"category_id": true, "brand_id": true, "supplier_id": true,
	"warehouse_id": true, "register_id": true, "register_name": true, "session_id": true,
	"cashier_id": true, "cashier_name": true, "product_variant_id": true, "sale_id": true,
	"product_type": true, "is_active": true, "unit_of_measure": true,
	"track_inventory": true, "archived": true, "fiscal_year": true,
	"supplier_name": true, "customer_name": true, "payment_method": true,
	"warehouse_name": true, "payment_terms": true, "currency": true,
	"journal_type": true, "transaction_type": true, "return_reason": true,
	"void_reason": true, "cancel_reason": true, "return_type": true,
	"return_number": true, "subscription_number": true, "transaction_number": true,
	"order_number": true, "invoice_number": true, "receipt_number": true,
	"reference_number": true, "payment_type": true, "document_type": true,
	"reason": true, "number": true, "name": true, "method": true,
	"movement_type":   true,
	"approval_status": true, "color": true, "inspection_type": true,
	"promotion_type": true, "template_type": true, "report_type": true,
}

func isAllowedGroupByField(field string) bool {
	return allowedGroupByFields[field]
}

type compiledFilterResult struct {
	params            plugincaps.QueryPageParams
	filters           map[string]any
	whereSQL          string
	args              []any
	groupBy           string
	groupValue        string
	grouped           bool
	includeGroupItems bool
	columnProjection  []string
}

func init() {
	if env := os.Getenv("MAX_GROUP_CARDINALITY"); env != "" {
		if val, err := strconv.ParseInt(env, 10, 32); err == nil && val > 0 {
			maxGroupCardinality = int32(val)
		}
	}
}

func (r *PostgresEntityRepository) compileFilterResult(
	ctx context.Context,
	entity string,
	table string,
	params plugincaps.QueryPageParams,
) (compiledFilterResult, error) {
	params.GroupBy = strings.TrimSpace(params.GroupBy)

	filters := injectIncludeArchived(params.Filters, params.IncludeArchived)
	columnProjection := extractColumnProjection(filters)
	r.dropUnknownFilterColumns(ctx, table, filters)
	whereSQL, args, err := r.buildWhereWithSearchAndAdvanced(
		ctx,
		entity,
		table,
		filters,
		params.Query,
		params.SearchFields,
		params.AdvancedQuery,
		1,
	)
	if err != nil {
		return compiledFilterResult{}, err
	}

	groupBy := strings.TrimSpace(params.GroupBy)
	groupValue := strings.TrimSpace(params.GroupValue)
	grouped := params.GroupBuckets || groupBy != ""
	if grouped {
		if err := r.validateGroupedQueryField(ctx, table, groupBy); err != nil {
			return compiledFilterResult{}, err
		}
	}

	return compiledFilterResult{
		params:            params,
		filters:           filters,
		whereSQL:          whereSQL,
		args:              args,
		groupBy:           groupBy,
		groupValue:        groupValue,
		grouped:           grouped,
		includeGroupItems: !grouped || params.IncludeGroupItems,
		columnProjection:  columnProjection,
	}, nil
}

func (r *PostgresEntityRepository) validateGroupedQueryField(
	ctx context.Context,
	table string,
	groupBy string,
) error {
	if err := sqlbuilder.ValidateGroupByCount([]string{groupBy}); err != nil {
		return err
	}
	// The group keys are returned to the caller, so a secret is never one.
	if !safeColumn.MatchString(groupBy) || entitypolicy.IsSecretField(groupBy) {
		return apperr.BadRequest("invalid group_by field")
	}
	exists, err := r.columnExistsErr(ctx, table, groupBy)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	// Virtual keys are grouped from metadata / raw_payload and stay allowlisted.
	if isAllowedGroupByField(groupBy) {
		hasMeta, err := r.columnExistsErr(ctx, table, "metadata")
		if err != nil {
			return err
		}
		if hasMeta {
			return nil
		}
		hasPayload, err := r.columnExistsErr(ctx, table, "raw_payload")
		if err != nil {
			return err
		}
		if hasPayload {
			return nil
		}
	}
	return apperr.BadRequest(fmt.Sprintf("invalid group_by field: %q", groupBy))
}

// ListData returns paginated rows without computing total count.
func (r *PostgresEntityRepository) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	defer TrackQuery(ctx, "ListData", entity, time.Now(), "postgres_entity_filter.ListData")()
	ctx = r.readCtx(ctx)
	entityKey := normalizeEntityKey(entity)
	scope := tenant.FromContext(ctx)
	if err := validateReadScope(entityKey, scope); err != nil {
		return nil, err
	}
	filters = normalizeAndScopeEntityFilters(ctx, entity, filters)

	items, _, err := r.listInternalWithTotal(ctx, entity, filters, limit, offset, false, false)
	return items, err
}

// scopeFilterEntityRows drops rows outside the caller's tenant and, for a
// company-scoped entity, outside the caller's company. An entity that is not
// company-scoped (role assignments, users) keeps rows of every company: its
// read scope is decided in SQL.
func scopeFilterEntityRows(ctx context.Context, entity string, rows []map[string]any) []map[string]any {
	scope := tenant.FromContext(ctx)
	companyID := scope.CompanyID
	if !entitypolicy.IsCompanyScoped(entity) {
		companyID = ""
	}
	if scope.TenantID == "" && companyID == "" {
		return rows
	}
	return spec.FilterEntityRows(ctx, rows, scope.TenantID, companyID)
}

func (r *PostgresEntityRepository) QueryEntityData(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
	cb func(map[string]any) error,
) error {
	defer TrackQuery(ctx, "QueryEntityData", entity, time.Now(), "postgres_entity_filter.QueryEntityData")()
	ctx = r.readCtx(ctx)

	entityKey := normalizeEntityKey(entity)
	if err := validateReadScope(entityKey, tenant.FromContext(ctx)); err != nil {
		return err
	}
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return err
	}
	compiled, err := r.compileFilterResult(ctx, entity, table, params)
	if err != nil {
		return err
	}
	sortClause, sortArgs := r.resolveSortClause(ctx, table, compiled.params.Sort, "id ASC", "", true, len(compiled.args)+1)
	compiled.args = append(compiled.args, sortArgs...)

	colList, err := r.resolveFilterColumnList(ctx, entityKey, table, compiled.columnProjection)
	if err != nil {
		return err
	}
	if colList == "" {
		return fmt.Errorf("no columns available for %s", entity)
	}

	pg, err := normalizeOffsetPagination(params.Limit, params.Offset)
	if err != nil {
		return err
	}

	// Apply the normalized page limit and offset.
	limitOffsetSQL := ""
	if pg.limit > 0 {
		compiled.args = append(compiled.args, pg.limit, pg.offset)
		limitOffsetSQL = fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(compiled.args)-1, len(compiled.args))
	}

	tbl, err := pgkit.QuoteTableRef(table)
	if err != nil {
		return err
	}
	dataSQL := pgkit.FormatSQL(
		"SELECT row_to_json(t) FROM (SELECT %s FROM %s %s ORDER BY %s%s) t",
		pgkit.LiteralSQL(colList),
		tbl,
		pgkit.LiteralSQL(compiled.whereSQL),
		pgkit.LiteralSQL(sortClause),
		pgkit.LiteralSQL(limitOffsetSQL),
	).SQL()

	q := r.querier(ctx)
	rows, err := q.Query(ctx, dataSQL, compiled.args...)
	if err != nil {
		logEntityAttrFailure(ctx, "db.entity.filter.query_failed", "repository.PostgresEntityRepository.QueryEntityData", "query", "entity", entityKey, err)
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			logEntityAttrFailure(ctx, "db.entity.filter.scan_failed", "repository.PostgresEntityRepository.QueryEntityData", "scan", "entity", entityKey, err)
			return err
		}
		var item map[string]any
		if err := json.Unmarshal(raw, &item); err != nil {
			logEntityAttrFailure(ctx, "db.entity.filter.unmarshal_failed", "repository.PostgresEntityRepository.QueryEntityData", "unmarshal", "entity", entityKey, err)
			return err
		}
		if err := cb(item); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		logEntityAttrFailure(ctx, "db.entity.filter.rows_err", "repository.PostgresEntityRepository.QueryEntityData", "rows_err", "entity", entityKey, err)
		return err
	}
	return nil
}

func (r *PostgresEntityRepository) CountEntity(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (int64, error) {
	defer TrackQuery(ctx, "CountEntity", entity, time.Now(), "postgres_entity_filter.CountEntity")()
	ctx = r.readCtx(ctx)

	if err := validateReadScope(normalizeEntityKey(entity), tenant.FromContext(ctx)); err != nil {
		return 0, err
	}
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return 0, err
	}
	compiled, err := r.compileFilterResult(ctx, entity, table, params)
	if err != nil {
		return 0, err
	}
	var total int64
	if err := r.querier(ctx).QueryRow(ctx, "SELECT count(*) FROM "+table+" "+compiled.whereSQL, compiled.args...).Scan(&total); err != nil {
		logEntityAttrFailure(ctx, "db.entity.count_entity.failed", "repository.PostgresEntityRepository.CountEntity", "query", "entity", normalizeEntityKey(entity), err)
		return 0, err
	}
	return total, nil
}
