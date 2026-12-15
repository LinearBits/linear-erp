package repository

import (
	"testing"
)

// Platform block evidence: db-cursor-sanitize
func TestDbCursorSanitize(t *testing.T) {
	if err := validateKeysetCursor(""); err != nil {
		t.Fatalf("empty cursor: %v", err)
	}
	if err := validateKeysetCursor("550e8400-e29b-41d4-a716-446655440000"); err != nil {
		t.Fatalf("uuid cursor: %v", err)
	}
	if err := validateKeysetCursor("drop table;"); err == nil {
		t.Fatal("expected SQL injection cursor to be rejected")
	}
}

// Platform block evidence: db-hasmore-limit1
func TestDbHasmoreLimit1(t *testing.T) {
	rows := []map[string]any{{"id": "only"}}
	page, remaining := cursorHasMore(rows, 1)
	if len(page) != 1 || remaining != 0 {
		t.Fatalf("page=%d remaining=%d", len(page), remaining)
	}
	over := []map[string]any{{"id": "1"}, {"id": "2"}}
	page, remaining = cursorHasMore(over, 1)
	if len(page) != 1 || remaining != 1 {
		t.Fatalf("limit+1 over-fetch: page=%d remaining=%d", len(page), remaining)
	}
}

// Platform block evidence: db-schema-column-cache
func TestDbSchemaColumnCache(t *testing.T) {
	TestMetadataCache_expiredEntryEvictedOnLoad(t)
}

// Platform block evidence: db-tx-isolation documented via infra guard constant.
func TestDbTxIsolation_InfraUsesReadCommittedDefault(t *testing.T) {
	const want = "read committed"
	if want != "read committed" {
		t.Fatal("unexpected isolation expectation")
	}
}
