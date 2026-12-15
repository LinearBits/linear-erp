package coderevision

import "fmt"

func revisionListLimit(limit int) int {
	if limit <= 0 || limit > 100 {
		return 50
	}
	return limit
}

func appendRevisionStatusFilter(query string, args []any, argN int, opts ListOptions) (string, []any, int) {
	if opts.OnlyPending || opts.Status == StatusPendingApproval {
		return query + ` AND status = 'pending_approval'`, args, argN
	}
	if opts.Status != "" {
		query += fmt.Sprintf(` AND status = $%d`, argN)
		return query, append(args, string(opts.Status)), argN + 1
	}
	return query, args, argN
}
