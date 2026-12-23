package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/customfields"
)

// resolveSortClause is the ORDER BY of a list and the parameters it needs,
// numbered from nextParam: the key of a company's own field is always bound.
func (r *PostgresEntityRepository) resolveSortClause(
	ctx context.Context,
	table string,
	sortExpr string,
	defaultClause string,
	columnPrefix string,
	appendStableID bool,
	nextParam int,
) (string, []any) {
	trimmed := strings.TrimSpace(sortExpr)
	if trimmed == "" {
		return defaultClause, nil
	}
	var args []any
	parts := strings.Split(trimmed, ",")
	orderParts := make([]string, 0, len(parts)+1)
	hasID := false
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			continue
		}
		dir := "ASC"
		if strings.HasPrefix(token, "-") {
			dir = "DESC"
			token = strings.TrimSpace(token[1:])
		} else if strings.HasPrefix(token, "+") {
			token = strings.TrimSpace(token[1:])
		}
		if key, custom := customfields.KeyOf(token); custom && r.tableHasColumn(ctx, table, customfields.Column) {
			// Most records have no value for a field of the company's own; they
			// follow the ones that do, in either direction.
			args = append(args, key)
			value := customfields.SortSQL(columnPrefix, fmt.Sprintf("$%d", nextParam+len(args)-1))
			orderParts = append(orderParts, value+" "+dir+" NULLS LAST")
			continue
		}
		if token == "" || !safeColumn.MatchString(token) {
			continue
		}
		if !r.tableHasColumn(ctx, table, token) {
			continue
		}
		if token == "id" {
			hasID = true
		}
		orderParts = append(orderParts, fmt.Sprintf("%s%s %s", columnPrefix, token, dir))
	}
	if len(orderParts) == 0 {
		return defaultClause, nil
	}
	if appendStableID && !hasID {
		orderParts = append(orderParts, fmt.Sprintf("%sid ASC", columnPrefix))
	}
	return strings.Join(orderParts, ", "), args
}
