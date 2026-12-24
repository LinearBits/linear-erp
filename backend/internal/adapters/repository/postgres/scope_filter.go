package postgres

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

// AppendTenantFilter appends "AND tenant_id = $N" when tenantID is non-empty.
func AppendTenantFilter(q string, args []any, tenantID string) (string, []any) {
	tenantID = strings.TrimSpace(tenantID)
	if tenantID == "" {
		return q, args
	}
	args = append(args, tenantID)
	return q + fmt.Sprintf(" AND tenant_id = $%d", len(args)), args
}

// AppendRecordScopeFilters binds the same server-owned predicates as entity lists.
func AppendRecordScopeFilters(q string, args []any, entity string, filters map[string]any) (string, []any) {
	filters = entitypolicy.ApplyDefaultArchivedFilter(entity, filters)
	keys := make([]string, 0, len(filters))
	for key := range filters {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	args = append([]any(nil), args...)
	column := func(name string) (string, error) { return fmt.Sprintf("%q", name), nil }
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	var sql strings.Builder
	sql.WriteString(q)
	for _, key := range keys {
		if alternatives, ok := filters[key].(entitypolicy.RowAlternatives); ok {
			cond, err := alternatives.SQL(column, arg)
			if err != nil {
				cond = "FALSE"
			}
			sql.WriteString(" AND " + cond)
			continue
		}
		fmt.Fprintf(&sql, " AND %q = %s", key, arg(filters[key]))
	}
	return sql.String(), args
}

// AppendDataScopeFilters binds the caller's entity data scope predicates from ctx.
func AppendDataScopeFilters(ctx context.Context, q string, args []any, entity string) (string, []any) {
	return AppendRecordScopeFilters(q, args, entity, authcore.ApplyDataScopeToFilters(ctx, entity, nil))
}

// AppendRoleRecordScopeFilters binds the caller's role record predicates from ctx.
func AppendRoleRecordScopeFilters(ctx context.Context, q string, args []any, entity string) (string, []any) {
	return AppendRecordScopeFilters(q, args, entity, authcore.RoleRecordFilters(ctx, entity, nil))
}
