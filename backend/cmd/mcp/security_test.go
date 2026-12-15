package main

import (
	"strings"
	"testing"
)

func TestValidateSQL(t *testing.T) {
	t.Setenv("MCP_ALLOW_WRITES", "")

	cases := []struct {
		sql     string
		wantErr string
	}{
		{"SELECT 1", ""},
		{"SELECT * FROM users", ""},
		{"SELECT 1;", ""},
		{"SELECT 1; DROP TABLE users", "multi-statement"},
		{"DROP TABLE users", "DDL"},
		{"INSERT INTO users VALUES (1)", "write operations"},
		{"UPDATE users SET name = 'x'", "write operations"},
		{"DELETE FROM users", "write operations"},
		{"WITH x AS (DELETE FROM t RETURNING *) SELECT * FROM x", "write operations"},
		{"WITH x AS (SELECT 1) SELECT * FROM x", ""},
		{"SELECT pg_sleep(60)", "privileged"},
	}

	for _, tc := range cases {
		err := validateSQL(tc.sql)
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("validateSQL(%q) unexpected error: %v", tc.sql, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("validateSQL(%q) = %v, want error containing %q", tc.sql, err, tc.wantErr)
		}
	}
}

func TestValidateSQL_writesAllowed(t *testing.T) {
	t.Setenv("MCP_ALLOW_WRITES", "1")

	if err := validateSQL("INSERT INTO audit_logs (id) VALUES ('x')"); err != nil {
		t.Errorf("expected insert allowed with MCP_ALLOW_WRITES=1, got: %v", err)
	}
	if err := validateSQL("DROP TABLE users"); err == nil {
		t.Error("expected DDL blocked even with MCP_ALLOW_WRITES=1")
	}
}

func TestValidateTableName(t *testing.T) {
	if err := validateTableName("users"); err != nil {
		t.Errorf("valid name rejected: %v", err)
	}
	if err := validateTableName("users; DROP"); err == nil {
		t.Error("expected injection attempt to fail")
	}
}

func TestClampRowLimit(t *testing.T) {
	if got := clampRowLimit(nil); got != defaultRowLimit {
		t.Errorf("nil limit = %d, want %d", got, defaultRowLimit)
	}
	over := 5000
	if got := clampRowLimit(&over); got != maxRowLimit {
		t.Errorf("over limit = %d, want %d", got, maxRowLimit)
	}
}
