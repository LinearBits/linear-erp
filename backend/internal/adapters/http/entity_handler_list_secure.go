package http

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func buildAdvancedQueryPageParams(req normalizedListRequest) plugincaps.QueryPageParams {
	return plugincaps.QueryPageParams{
		Filters:            req.filters,
		Query:              req.request.Q,
		SearchFields:       req.request.SearchFields,
		GroupBy:            req.request.GroupBy,
		GroupValue:         req.request.GroupValue,
		GroupBuckets:       req.request.GroupBuckets,
		IncludeGroupItems:  req.includeItems,
		Sort:               req.request.Sort,
		Limit:              int32Clamped(req.limit),
		Offset:             req.offset,
		IncludeTotal:       req.countMode != countModePending,
		IncludeTotalGroups: true,
		AdvancedQuery:      req.request.Query,
		IncludeArchived:    boolFromQueryMap(req.request.Query, "include_archived"),

		AllowFirstPageTotal: req.countMode == countModePending && req.includeItems,
	}
}

// secureListItems applies data-scope filtering and field-permission stripping to
// list rows before they are returned to the client (defense in depth), and
// takes out the columns the list selected for that check alone.
func (h *EntityHandler) secureListItems(
	ctx context.Context,
	req normalizedListRequest,
	items []map[string]any,
) []map[string]any {
	return withoutColumns(h.access().ReadableRows(ctx, req.entity, items), req.scopeOnlyColumns)
}

// listProjection is the column list a list selects and the columns in it the
// caller did not ask for. The data-scope check reads the owner (or the
// customer, or the employee) off each row, so a list that selects named
// columns, the caller's or the entity's default ones, selects those too: left
// out, every row of a caller who sees its own records failed the check and the
// page came back empty under a correct total. The extra columns are removed
// from the rows after the check, so the rows keep the shape that was asked
// for. A caller who sees every row has no scope columns and its projection is
// the one it sent.
func listProjection(entity string, requested, scopeColumns []string) (projection, scopeOnly []string) {
	asked := requested
	if len(asked) == 0 {
		asked = repository.DefaultListColumns(entity)
	}
	// With no named columns the list returns whole rows.
	if len(asked) == 0 {
		return requested, nil
	}
	for _, column := range scopeColumns {
		selected := slices.ContainsFunc(asked, func(name string) bool { return strings.EqualFold(strings.TrimSpace(name), column) })
		// id, tenant_id and company_id are in every projection.
		if !selected && column != "id" && column != "tenant_id" && column != "company_id" {
			scopeOnly = append(scopeOnly, column)
		}
	}
	if len(scopeOnly) == 0 {
		return requested, nil
	}
	return append(slices.Clone(asked), scopeOnly...), scopeOnly
}

// withoutColumns returns copies of the rows without the named columns. The
// rows can be shared with the list cache, so they are not changed in place.
func withoutColumns(rows []map[string]any, columns []string) []map[string]any {
	if len(columns) == 0 {
		return rows
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		out[i] = maps.Clone(row)
		for _, column := range columns {
			delete(out[i], column)
		}
	}
	return out
}

// stripReadRestrictedFieldsBatch removes the fields the caller may not read
// from every row of a list response.
func (h *EntityHandler) stripReadRestrictedFieldsBatch(
	ctx context.Context,
	entity string,
	items []map[string]any,
) []map[string]any {
	if len(items) == 0 {
		return items
	}
	access := h.access()
	out := make([]map[string]any, len(items))
	for i, item := range items {
		out[i] = access.Readable(ctx, entity, item)
	}
	return out
}

func (r normalizedListRequest) responseSize() int {
	if r.responseModePaginated {
		return r.size
	}
	return r.limit
}
