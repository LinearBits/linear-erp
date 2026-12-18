package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	dbpkg "github.com/LinearBits/linear-erp/internal/platform/db"
)

func executeRawSQL(ctx context.Context, dbPool *pgxpool.Pool, arguments json.RawMessage) (any, error) {
	var args struct {
		SQL   string `json:"sql"`
		Limit *int   `json:"limit"`
	}
	if err := json.Unmarshal(arguments, &args); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if err := validateSQL(args.SQL); err != nil {
		return nil, err
	}

	maxLimit := clampRowLimit(args.Limit)

	queryCtx, cancel := withQueryTimeout(ctx)
	defer cancel()

	// validateSQL only screens keywords: COMMENT ON, SELECT setval(...) and the
	// like pass it. With writes off the statement runs in a read-only
	// transaction, so Postgres itself refuses whatever would change data.
	var db dbpkg.DBTX = dbPool
	if !writesAllowed() {
		tx, err := dbPool.BeginTx(queryCtx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback(context.Background()) }()
		db = tx
	}

	// Check if it returns rows (strip leading SQL comments before prefix checks).
	if isRowReturningSQL(args.SQL) {
		rows, err := db.Query(queryCtx, args.SQL)
		if err != nil {
			return nil, err
		}
		defer rows.Close()

		fields := rows.FieldDescriptions()
		results := make([]map[string]any, 0, maxLimit)
		truncated := false

		for rows.Next() {
			if len(results) >= maxLimit {
				truncated = true
				break
			}
			values, err := rows.Values()
			if err != nil {
				return nil, err
			}
			rowMap := make(map[string]any)
			for i, field := range fields {
				rowMap[string(field.Name)] = values[i]
			}
			results = append(results, rowMap)
		}

		if err := rows.Err(); err != nil {
			return nil, err
		}

		// Format output as pretty-printed JSON
		var textResult string
		if len(results) == 0 {
			textResult = "[] (No rows returned)"
		} else {
			prettyJSON, err := json.MarshalIndent(results, "", "  ")
			if err != nil {
				return nil, fmt.Errorf("failed to marshal results: %w", err)
			}
			textResult = string(prettyJSON)
		}

		if truncated {
			textResult += fmt.Sprintf(
				"\n\n[Warning: Results truncated at %d rows. Use the 'limit' parameter (max %d) or narrow the query.]",
				maxLimit,
				maxRowLimit,
			)
		}

		return map[string]any{
			"content": []map[string]any{
				{
					"type": "text",
					"text": textResult,
				},
			},
		}, nil
	}

	// For INSERT, UPDATE, DELETE, etc. (only when MCP_ALLOW_WRITES=1)
	tag, err := db.Exec(queryCtx, args.SQL)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": fmt.Sprintf(
					"Query executed successfully.\nCommand Tag: %s\nRows Affected: %d",
					tag.String(),
					tag.RowsAffected(),
				),
			},
		},
	}, nil
}

func stripLeadingSQLComments(sql string) string {
	s := strings.TrimSpace(sql)
	for {
		switch {
		case strings.HasPrefix(s, "--"):
			if nl := strings.IndexByte(s, '\n'); nl >= 0 {
				s = strings.TrimSpace(s[nl+1:])
			} else {
				return ""
			}
		case strings.HasPrefix(s, "/*"):
			if end := strings.Index(s[2:], "*/"); end >= 0 {
				s = strings.TrimSpace(s[end+4:])
			} else {
				return ""
			}
		default:
			return s
		}
	}
}

func isRowReturningSQL(sql string) bool {
	lower := strings.ToLower(stripLeadingSQLComments(sql))
	for _, prefix := range []string{"select", "explain", "show", "with", "values", "table"} {
		if lower == prefix || strings.HasPrefix(lower, prefix+" ") || strings.HasPrefix(lower, prefix+"\t") || strings.HasPrefix(lower, prefix+"\n") || strings.HasPrefix(lower, prefix+"(") {
			return true
		}
	}
	return strings.Contains(lower, "returning")
}
