package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	defaultQueryTimeout = 30 * time.Second
	maxRowLimit         = 1000
	defaultRowLimit     = 100
	maxSearchQueryLen   = 128
	maxSQLLen           = 32 * 1024
)

var (
	safeIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
	nonIdent       = regexp.MustCompile(`[^a-z0-9_]+`)
)

// tokenizeSQL normalizes SQL to space-delimited lowercase tokens for keyword scanning.
func tokenizeSQL(sql string) string {
	return " " + nonIdent.ReplaceAllString(strings.ToLower(sql), " ") + " "
}

// writesAllowed returns true when MCP_ALLOW_WRITES=1 (local dev only).
func writesAllowed() bool {
	return os.Getenv("MCP_ALLOW_WRITES") == "1"
}

func validateTableName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("table_name is required")
	}
	if !safeIdentifier.MatchString(name) {
		return fmt.Errorf("invalid table name %q: only alphanumeric and underscore allowed", name)
	}
	return nil
}

func clampRowLimit(limit *int) int {
	if limit == nil || *limit <= 0 {
		return defaultRowLimit
	}
	if *limit > maxRowLimit {
		return maxRowLimit
	}
	return *limit
}

func withQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, defaultQueryTimeout)
}

// validateSQL guards against multi-statement injection and disallowed operations.
func validateSQL(sql string) error {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return fmt.Errorf("sql argument is required")
	}
	if len(trimmed) > maxSQLLen {
		return fmt.Errorf("sql too long (max %d bytes)", maxSQLLen)
	}

	// Reject multi-statement batches (e.g. "SELECT 1; DROP TABLE users").
	if idx := strings.Index(trimmed, ";"); idx >= 0 {
		rest := strings.TrimSpace(trimmed[idx+1:])
		if rest != "" {
			return fmt.Errorf("multi-statement SQL is not allowed")
		}
	}

	// Tokenize so keywords inside parentheses/CTEs are still detected.
	tokens := tokenizeSQL(trimmed)

	// Always block destructive DDL regardless of MCP_ALLOW_WRITES.
	for _, blocked := range []string{" drop ", " truncate ", " alter ", " create ", " grant ", " revoke "} {
		if strings.Contains(tokens, blocked) {
			return fmt.Errorf("DDL statements are not allowed via MCP")
		}
	}

	if !writesAllowed() {
		for _, blocked := range []string{" insert ", " update ", " delete ", " merge ", " call ", " copy ", " into "} {
			if strings.Contains(tokens, blocked) {
				return fmt.Errorf("write operations are disabled; set MCP_ALLOW_WRITES=1 to enable (local dev only)")
			}
		}
	}

	// Block privileged/side-effect functions regardless of write mode.
	for _, blocked := range []string{
		" pg_sleep ", " pg_read_file ", " pg_ls_dir ", " lo_import ", " lo_export ",
		" dblink ", " pg_terminate_backend ", " set_config ", " pg_reload_conf ",
	} {
		if strings.Contains(tokens, blocked) {
			return fmt.Errorf("privileged database functions are not allowed via MCP")
		}
	}

	return nil
}

func validateSearchQuery(query string) error {
	query = strings.TrimSpace(query)
	if query == "" {
		return fmt.Errorf("query argument is required")
	}
	if len(query) > maxSearchQueryLen {
		return fmt.Errorf("query too long (max %d characters)", maxSearchQueryLen)
	}
	return nil
}
