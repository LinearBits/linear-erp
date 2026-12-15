package postgres

import (
	"fmt"
	"sort"
	"strings"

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
	for _, key := range keys {
		args = append(args, filters[key])
		q += fmt.Sprintf(" AND %q = $%d", key, len(args))
	}
	return q, args
}
