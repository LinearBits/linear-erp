package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logQueryPageFailure(ctx context.Context, event, step, entityKey string, err error) (plugincaps.QueryPageResult, error) {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "repository.PostgresEntityRepository.QueryEntityPage"),
		slog.String(logging.FieldFailureStep, step),
		slog.String("entity", entityKey),
	)
	return plugincaps.QueryPageResult{}, err
}

func (r *PostgresEntityRepository) QueryEntityPage(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	defer TrackQuery(ctx, "QueryEntityPage", entity, time.Now(), "postgres_entity_filter.QueryEntityPage")()
	ctx = r.readCtx(ctx)

	entityKey := normalizeEntityKey(entity)
	if err := validateReadScope(entityKey, tenant.FromContext(ctx)); err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	table, err := r.resolveReadTable(entity)
	if err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	pg, err := normalizeOffsetPagination(params.Limit, params.Offset)
	if err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	q := r.querier(ctx)
	compiled, err := r.compileFilterResult(ctx, entity, table, params)
	if err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	sortClause := r.resolveSortClause(ctx, table, compiled.params.Sort, "id ASC", "", true)

	if compiled.grouped {
		hasCol := r.tableHasColumn(ctx, table, compiled.groupBy)
		hasMeta := r.tableHasColumn(ctx, table, "metadata")
		hasRawPayload := r.tableHasColumn(ctx, table, "raw_payload")
		groupExpr := resolveEntityGroupExpr(hasCol, hasMeta, hasRawPayload, compiled.groupBy)
		result := plugincaps.QueryPageResult{
			Items:       []map[string]any{},
			Groups:      map[string][]map[string]any{},
			GroupCounts: map[string]int64{},
			GroupOrder:  []string{},
			GroupBy:     compiled.groupBy,
		}

		groupArgs := append([]any{}, compiled.args...)
		groupsSQL := ""
		groupLimit := capGroupPageLimit(pg.limit)
		if compiled.groupValue != "" {
			groupArgs = append(groupArgs, compiled.groupValue)
			groupsSQL = groupedKeysSQL(groupExpr, table, compiled.whereSQL, true, len(groupArgs))
		} else {
			groupArgs = append(groupArgs, groupLimit, pg.offset)
			groupsSQL = groupedKeysSQL(groupExpr, table, compiled.whereSQL, false, len(groupArgs))
		}
		groupRows, err := q.Query(ctx, groupsSQL, groupArgs...)
		if err != nil {
			return logQueryPageFailure(ctx, "db.entity.query_page.grouped.groups_query_failed", "groups_query", entityKey, err)
		}
		var total int64
		for groupRows.Next() {
			var groupKey string
			var groupCount int64
			if err := groupRows.Scan(&groupKey, &groupCount); err != nil {
				groupRows.Close()
				return logQueryPageFailure(ctx, "db.entity.query_page.grouped.groups_scan_failed", "groups_scan", entityKey, err)
			}
			result.GroupOrder = append(result.GroupOrder, groupKey)
			result.Groups[groupKey] = []map[string]any{}
			result.GroupCounts[groupKey] = groupCount
			total += groupCount
		}
		if err := groupRows.Err(); err != nil {
			groupRows.Close()
			return logQueryPageFailure(ctx, "db.entity.query_page.grouped.groups_rows_err", "groups_rows_err", entityKey, err)
		}
		groupRows.Close()

		totalGroups := int64(len(result.GroupOrder))
		allGroupsListed := compiled.groupValue == "" && pg.offset == 0 && totalGroups < int64(groupLimit)
		if compiled.params.IncludeTotal || (params.AllowFirstPageTotal && allGroupsListed) {
			if !allGroupsListed {
				if err := q.QueryRow(ctx, "SELECT count(*) FROM "+table+" "+compiled.whereSQL, compiled.args...).Scan(&total); err != nil {
					return logQueryPageFailure(ctx, "db.entity.query_page.grouped.count_failed", "count", entityKey, err)
				}
			}
			result.Total = &total
		}
		if compiled.params.IncludeTotalGroups {
			if !allGroupsListed {
				countGroupsSQL := groupedCountSQL(groupExpr, table, compiled.whereSQL)
				if err := q.QueryRow(ctx, countGroupsSQL, compiled.args...).Scan(&totalGroups); err != nil {
					return logQueryPageFailure(ctx, "db.entity.query_page.grouped.count_groups_failed", "count_groups", entityKey, err)
				}
			}
			result.TotalGroups = &totalGroups
		}
		if len(result.GroupOrder) == 0 || !compiled.includeGroupItems {
			return result, nil
		}

		cols, err := r.resolveFilterColumnList(ctx, entityKey, table, compiled.columnProjection)
		if err != nil {
			return plugincaps.QueryPageResult{}, err
		}
		if cols == "" {
			return plugincaps.QueryPageResult{}, fmt.Errorf("no columns available for %s", entity)
		}

		dataArgs := append([]any{}, compiled.args...)
		dataArgs = append(dataArgs, result.GroupOrder)
		groupKeysArg := len(dataArgs)
		dataArgs = append(dataArgs, pg.limit)
		groupItemSortClause := r.resolveSortClause(ctx, table, compiled.params.Sort, "id ASC", "s.", true)
		groupRankSortClause := r.resolveSortClause(ctx, table, compiled.params.Sort, "id ASC", "", true)
		dataSQL := groupedItemsSQL(cols, groupExpr, table, compiled.whereSQL, groupKeysArg, groupItemSortClause, groupRankSortClause)
		dataRows, err := q.Query(ctx, dataSQL, dataArgs...)
		if err != nil {
			return logQueryPageFailure(ctx, "db.entity.query_page.grouped.data_query_failed", "data_query", entityKey, err)
		}
		for dataRows.Next() {
			var raw []byte
			var groupKey string
			if err := dataRows.Scan(&raw, &groupKey); err != nil {
				dataRows.Close()
				return logQueryPageFailure(ctx, "db.entity.query_page.grouped.data_scan_failed", "data_scan", entityKey, err)
			}
			item := map[string]any{}
			if err := json.Unmarshal(raw, &item); err != nil {
				dataRows.Close()
				return logQueryPageFailure(ctx, "db.entity.query_page.grouped.data_unmarshal_failed", "data_unmarshal", entityKey, err)
			}
			delete(item, "_group_rank")
			result.Groups[groupKey] = append(result.Groups[groupKey], item)
		}
		if err := dataRows.Err(); err != nil {
			dataRows.Close()
			return logQueryPageFailure(ctx, "db.entity.query_page.grouped.data_rows_err", "data_rows_err", entityKey, err)
		}
		dataRows.Close()

		totalItems := 0
		for _, groupKey := range result.GroupOrder {
			totalItems += len(result.Groups[groupKey])
		}
		flattened := make([]map[string]any, 0, totalItems)
		for _, groupKey := range result.GroupOrder {
			flattened = append(flattened, result.Groups[groupKey]...)
		}
		result.Items = flattened
		totalRows := int64(0)
		if result.Total != nil {
			totalRows = *result.Total
		}
		reportedGroups := int64(0)
		if result.TotalGroups != nil {
			reportedGroups = *result.TotalGroups
		}
		logging.InfraEvent(
			ctx, slog.LevelDebug, "db.query.grouped.meta",
			slog.String("entity", entity),
			slog.String("table", table),
			slog.String("query_fingerprint", "QueryEntityPage:"+entity+":grouped"),
			slog.String("group_by", compiled.groupBy),
			slog.Int("group_page_size", int(pg.limit)),
			slog.Int("group_offset", int(pg.offset)),
			slog.Int("returned_groups", len(result.GroupOrder)),
			slog.Int("returned_rows", len(result.Items)),
			slog.Int64("total_rows", totalRows),
			slog.Int64("total_groups", reportedGroups),
			slog.Bool("total_included", compiled.params.IncludeTotal),
		)
		return result, nil
	}

	result := plugincaps.QueryPageResult{
		Items:      make([]map[string]any, 0, pg.limit),
		GroupOrder: []string{},
	}
	colList, err := r.resolveFilterColumnList(ctx, entityKey, table, compiled.columnProjection)
	if err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	if colList == "" {
		return plugincaps.QueryPageResult{}, fmt.Errorf("no columns available for %s", entity)
	}

	dataArgs := append([]any{}, compiled.args...)
	dataArgs = append(dataArgs, pg.limit, pg.offset)
	if compiled.params.IncludeTotal {
		dataSQL := fmt.Sprintf(
			sqlListWithTotal,
			table,
			compiled.whereSQL,
			colList,
			table,
			compiled.whereSQL,
			sortClause,
			len(dataArgs)-1,
			len(dataArgs),
		)
		rows, err := q.Query(ctx, dataSQL, dataArgs...)
		if err != nil {
			return logQueryPageFailure(ctx, "db.entity.query_page.flat.query_failed", "query", entityKey, err)
		}
		defer rows.Close()
		var total int64
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw, &total); err != nil {
				return logQueryPageFailure(ctx, "db.entity.query_page.flat.scan_failed", "scan", entityKey, err)
			}
			item := map[string]any{}
			if err := json.Unmarshal(raw, &item); err != nil {
				return logQueryPageFailure(ctx, "db.entity.query_page.flat.unmarshal_failed", "unmarshal", entityKey, err)
			}
			result.Items = append(result.Items, item)
		}
		if err := rows.Err(); err != nil {
			return logQueryPageFailure(ctx, "db.entity.query_page.flat.rows_err", "rows_err", entityKey, err)
		}
		if len(result.Items) == 0 && pg.offset > 0 {
			if err := q.QueryRow(ctx, "SELECT count(*) FROM "+table+" "+compiled.whereSQL, compiled.args...).Scan(&total); err != nil {
				return logQueryPageFailure(ctx, "db.entity.query_page.flat.count_failed", "count", entityKey, err)
			}
		}
		result.Total = &total
		result.Items = scopeFilterEntityRows(ctx, entity, result.Items)
		return result, nil
	}

	dataSQL := fmt.Sprintf(sqlListWithoutTotal, colList, table, compiled.whereSQL, sortClause, len(dataArgs)-1, len(dataArgs))
	rows, err := q.Query(ctx, dataSQL, dataArgs...)
	if err != nil {
		return logQueryPageFailure(ctx, "db.entity.query_page.flat_no_total.query_failed", "query", entityKey, err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return logQueryPageFailure(ctx, "db.entity.query_page.flat_no_total.scan_failed", "scan", entityKey, err)
		}
		item := map[string]any{}
		if err := json.Unmarshal(raw, &item); err != nil {
			return logQueryPageFailure(ctx, "db.entity.query_page.flat_no_total.unmarshal_failed", "unmarshal", entityKey, err)
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return logQueryPageFailure(ctx, "db.entity.query_page.flat_no_total.rows_err", "rows_err", entityKey, err)
	}
	matched := len(result.Items)
	result.Items = scopeFilterEntityRows(ctx, entity, result.Items)
	if params.AllowFirstPageTotal && pg.offset == 0 && matched < int(pg.limit) && len(result.Items) == matched {
		total := int64(matched)
		result.FirstPageTotal = &total
	}
	return result, nil
}
