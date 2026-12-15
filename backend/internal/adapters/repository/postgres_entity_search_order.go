package repository

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entitystore"
)

// DefaultSearchFields are the columns a free-text search matches on when
// neither the caller nor the entity names any.
var DefaultSearchFields = entitystore.DefaultSearchFields

func normalizeSearchFields(searchFields []string) []string {
	if len(searchFields) > 0 {
		return searchFields
	}
	return DefaultSearchFields
}

// searchOrderBy orders search results newest first with id as the tie-break.
// columns come from getTableColumns, which double-quotes each name.
func searchOrderBy(columns []string) string {
	has := make(map[string]bool, len(columns))
	for _, column := range columns {
		has[strings.Trim(column, `"`)] = true
	}
	for _, column := range []string{"created_at", "updated_at"} {
		if has[column] {
			if has["id"] {
				return column + " DESC NULLS LAST, id"
			}
			return column + " DESC NULLS LAST"
		}
	}
	if has["id"] {
		return "id"
	}
	return columns[0]
}
