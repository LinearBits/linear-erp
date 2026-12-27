package testutil

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func paginate(items []map[string]any, limit, offset int32) []map[string]any {
	start := int(offset)
	if start > len(items) {
		start = len(items)
	}
	end := start + int(limit)
	if end > len(items) {
		end = len(items)
	}
	if limit <= 0 {
		return items[start:]
	}
	return items[start:end]
}

func (m *MockEntityRepository) applyDefaultFilters(filters map[string]any, items []map[string]any) []map[string]any {
	if len(filters) == 0 {
		return items
	}
	includeArchived, _ := filters["include_archived"].(bool)

	var out []map[string]any
	for _, item := range items {
		if !includeArchived {
			archived, _ := item["archived"].(bool)
			if archived {
				continue
			}
		}

		match := true
		for k, v := range filters {
			if k == "include_archived" || k == "include_archived_products" || k == "include_total" || k == "__skip_total" || k == "__fields" || k == "__full_row" {
				continue
			}
			if alternatives, ok := v.(entitypolicy.RowAlternatives); ok {
				if !alternatives.Matches(item) {
					match = false
					break
				}
				continue
			}
			if strings.Contains(k, "->>") {
				// Mock JSONB path matching: metadata->>'product_id'
				parts := strings.Split(k, "->>")
				if len(parts) == 2 {
					base := parts[0]
					key := strings.Trim(parts[1], "'")
					if baseMap, ok := item[base].(map[string]any); ok {
						if val, ok := baseMap[key]; !ok || asString(val) != asString(v) {
							match = false
							break
						}
					} else {
						match = false
						break
					}
				}
				continue
			}

			// Standard equality or advanced operators via suffix
			field := k
			op := "eq"
			if strings.HasSuffix(k, "_in") {
				field = strings.TrimSuffix(k, "_in")
				op = "in"
			} else if vMap, ok := v.(map[string]any); ok {
				if inVal, ok := vMap["$in"]; ok {
					op = "in"
					v = inVal
				} else if gtVal, ok := vMap["$gt"]; ok {
					op = "gt"
					v = gtVal
				} else if ltVal, ok := vMap["$lt"]; ok && len(vMap) == 1 {
					op = "lt"
					v = ltVal
				} else if ieqVal, ok := vMap["$ieq"]; ok {
					op = "ieq"
					v = ieqVal
				} else if ineVal, ok := vMap["$ine"]; ok {
					op = "ine"
					v = ineVal
				} else if neVal, ok := vMap["$ne"]; ok {
					op = "ne"
					v = neVal
				}
			}

			itemVal := asString(item[field])
			if op == "in" {
				vals, ok := v.([]string)
				if !ok {
					// try []any
					if anyVals, ok := v.([]any); ok {
						vals = make([]string, len(anyVals))
						for i, av := range anyVals {
							vals[i] = asString(av)
						}
					}
				}
				found := false
				for _, val := range vals {
					if itemVal == asString(val) {
						found = true
						break
					}
				}
				if !found {
					match = false
					break
				}
			} else if op == "ine" {
				texts, ok := v.([]string)
				if !ok {
					texts = []string{asString(v)}
				}
				if slices.ContainsFunc(texts, func(text string) bool {
					return strings.EqualFold(strings.TrimSpace(itemVal), strings.TrimSpace(text))
				}) {
					match = false
					break
				}
			} else if op == "ieq" {
				if !strings.EqualFold(strings.TrimSpace(itemVal), strings.TrimSpace(asString(v))) {
					match = false
					break
				}
			} else if op == "ne" {
				// A row without the field is not that value (SQL keeps it
				// only when the column has a default, as booleans here do).
				if item[field] != nil && itemVal == asString(v) {
					match = false
					break
				}
			} else if op == "gt" {
				if !mockGreater(item[field], v) {
					match = false
					break
				}
			} else if op == "lt" {
				if item[field] == nil || !mockGreater(v, item[field]) {
					match = false
					break
				}
			} else {
				if itemVal != asString(v) {
					match = false
					break
				}
			}
		}
		if match {
			out = append(out, item)
		}
	}
	return out
}

func (m *MockEntityRepository) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.RLock()
	defer m.mu.RUnlock()
	tenantID := tenant.FromContext(ctx).TenantID
	var items []map[string]any
	if tenantID == "" {
		items = m.allItems(entity)
	} else {
		items = m.itemsForTenant(entity, tenantID)
	}

	if m.ListFilterFunc != nil {
		items = m.ListFilterFunc(entity, filters, items)
	} else {
		items = m.applyDefaultFilters(filters, items)
	}
	// Map iteration is random; order by id like the real entity repository so
	// offset pagination is stable across pages.
	sort.SliceStable(items, func(i, j int) bool {
		return fmt.Sprint(items[i]["id"]) < fmt.Sprint(items[j]["id"])
	})
	total := int64(len(items))
	page := paginate(items, limit, offset)
	rows := make([]map[string]any, len(page))
	for i, item := range page {
		rows[i] = m.clone(item)
	}
	return rows, total, nil
}

func (m *MockEntityRepository) ListData(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	items, _, err := m.List(ctx, entity, filters, limit, offset)
	return items, err
}

func (m *MockEntityRepository) Count(ctx context.Context, entity string, filters map[string]any) (int64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	_, total, err := m.List(ctx, entity, filters, 0, 0)
	return total, err
}

func (m *MockEntityRepository) ListWithCursor(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit int32,
	cursor string,
) ([]map[string]any, int64, int64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	// Simple implementation ignoring cursor for now
	items, total, err := m.List(ctx, entity, filters, limit, 0)
	return items, total, 0, err
}

func (m *MockEntityRepository) ListForUpdate(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	delete(filters, "__skip_total")
	return m.List(ctx, entity, filters, limit, offset)
}

func (m *MockEntityRepository) Search(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	limit int32,
) ([]map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	items, _, err := m.SearchPage(ctx, entity, query, searchFields, limit, 0)
	return items, err
}

func (m *MockEntityRepository) SearchPage(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	m.mu.RLock()
	defer m.mu.RUnlock()
	tenantID := tenant.FromContext(ctx).TenantID
	if tenantID == "" {
		tenantID = "global"
	}
	items := m.itemsForTenant(entity, tenantID)
	// Basic implementation of search
	var filtered []map[string]any
	q := strings.ToLower(query)
	for _, item := range items {
		match := false
		if len(searchFields) == 0 {
			for _, val := range item {
				if strings.Contains(strings.ToLower(asString(val)), q) {
					match = true
					break
				}
			}
		} else {
			for _, field := range searchFields {
				if strings.Contains(strings.ToLower(asString(item[field])), q) {
					match = true
					break
				}
			}
		}
		if match {
			filtered = append(filtered, item)
		}
	}
	total := int64(len(filtered))
	return paginate(filtered, limit, offset), total, nil
}

func (m *MockEntityRepository) SearchPageData(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
	limit, offset int32,
) ([]map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	items, _, err := m.SearchPage(ctx, entity, query, searchFields, limit, offset)
	return items, err
}

func (m *MockEntityRepository) SearchCount(
	ctx context.Context,
	entity string,
	query string,
	searchFields []string,
) (int64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	_, total, err := m.SearchPage(ctx, entity, query, searchFields, 0, 0)
	return total, err
}

func (m *MockEntityRepository) Sum(
	ctx context.Context,
	entity string,
	column string,
	filters map[string]any,
) (float64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	items, _, err := m.List(ctx, entity, filters, 0, 0)
	if err != nil {
		return 0, err
	}
	var sum float64
	for _, item := range items {
		if val, ok := item[column].(float64); ok {
			sum += val
		} else if val, ok := item[column].(int64); ok {
			sum += float64(val)
		}
	}
	return sum, nil
}

func (m *MockEntityRepository) MaxUpdatedAt(
	ctx context.Context,
	entity string,
	filters map[string]any,
) (*time.Time, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	items, _, err := m.List(ctx, entity, filters, 0, 0)
	if err != nil {
		return nil, err
	}
	var max *time.Time
	for _, item := range items {
		updatedAtStr := asString(item["updated_at"])
		if updatedAtStr == "" {
			updatedAtStr = asString(item["created_at"])
		}
		if updatedAtStr != "" {
			t, _ := time.Parse(time.RFC3339, updatedAtStr)
			if max == nil || t.After(*max) {
				max = &t
			}
		}
	}
	return max, nil
}

func (m *MockEntityRepository) QueryEntityPage(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (plugincaps.QueryPageResult, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	items, total, err := m.List(ctx, entity, params.Filters, params.Limit, params.Offset)
	if err != nil {
		return plugincaps.QueryPageResult{}, err
	}
	return plugincaps.QueryPageResult{
		Items: items,
		Total: &total,
	}, nil
}

func (m *MockEntityRepository) QueryEntityData(ctx context.Context, entity string, params plugincaps.QueryPageParams, cb func(map[string]any) error) error {
	entity = entitypolicy.NormalizeEntity(entity)
	res, err := m.QueryEntityPage(ctx, entity, params)
	if err != nil {
		return err
	}
	for _, item := range res.Items {
		if err := cb(item); err != nil {
			return err
		}
	}
	return nil
}

func (m *MockEntityRepository) CountEntity(
	ctx context.Context,
	entity string,
	params plugincaps.QueryPageParams,
) (int64, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	res, err := m.QueryEntityPage(ctx, entity, params)
	if err != nil {
		return 0, err
	}
	return *res.Total, nil
}

func (m *MockEntityRepository) QueryAnalytical(
	ctx context.Context,
	entity string,
	opts plugincaps.Pagination,
	filters map[string]any,
	groupBy []plugincaps.GroupOption,
	aggregations []plugincaps.AggregationOption,
) ([]map[string]any, error) {
	entity = entitypolicy.NormalizeEntity(entity)
	items, _, err := m.List(ctx, entity, filters, int32(opts.Limit), int32(opts.Offset))
	return items, err
}

// mockGreater compares instants as time (a seeded time.Time against an
// RFC 3339 filter value), and everything else as text.
func mockGreater(itemRaw, filter any) bool {
	if it, ok := mockTime(itemRaw); ok {
		if ft, ok := mockTime(filter); ok {
			return it.After(ft)
		}
	}
	return asString(itemRaw) > asString(filter)
}

func mockTime(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, !t.IsZero()
	case *time.Time:
		if t != nil && !t.IsZero() {
			return *t, true
		}
	case string:
		for _, layout := range []string{time.RFC3339Nano, time.DateOnly} {
			if parsed, err := time.Parse(layout, t); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}
