package repository

import (
	"context"
	"fmt"
	"strings"
)

func (r *PostgresEntityRepository) resolveSortClause(
	ctx context.Context,
	table string,
	sortExpr string,
	defaultClause string,
	columnPrefix string,
	appendStableID bool,
) string {
	trimmed := strings.TrimSpace(sortExpr)
	if trimmed == "" {
		return defaultClause
	}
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
		return defaultClause
	}
	if appendStableID && !hasID {
		orderParts = append(orderParts, fmt.Sprintf("%sid ASC", columnPrefix))
	}
	return strings.Join(orderParts, ", ")
}
