package repository

import (
	"slices"
	"testing"
	"time"
)

func seedTestTableColumns(repo *PostgresEntityRepository, table string, columns ...string) {
	repo.tableColsCache.store(table, newTableColumnMetadata(columns, time.Now().Add(time.Hour)), 0)
}

func TestMetadataCache_expiredEntryEvictedOnLoad(t *testing.T) {
	cache := tableColumnCache{}
	now := time.Now()
	cache.store("orders", newTableColumnMetadata([]string{"total"}, now.Add(-time.Minute)), 0)

	if entry, _ := cache.load("orders", now); entry != nil {
		t.Fatal("expected expired cache miss")
	}
	if _, still := cache.entries["orders"]; still {
		t.Fatal("expected expired entry to be deleted on load")
	}
}

func TestEntityColumnMetadataSharesOneCatalogueLookup(t *testing.T) {
	pool := &recordingPool{columns: map[string]bool{"id": true, "total": true}}
	repo := &PostgresEntityRepository{db: pool}
	if exists, known := repo.columnExists(t.Context(), "orders", "total"); !exists || !known {
		t.Fatalf("known column: exists = %v, known = %v", exists, known)
	}
	if exists, known := repo.columnExists(t.Context(), "orders", "missing"); exists || !known {
		t.Fatalf("absent column: exists = %v, known = %v", exists, known)
	}
	columns, err := repo.getTableColumns(t.Context(), "orders")
	if err != nil || !slices.Equal(columns, []string{`"id"`, `"total"`}) {
		t.Fatalf("projection = %v, err = %v", columns, err)
	}
	if got := len(pool.querySQL); got != 1 {
		t.Fatalf("catalogue queries = %d, want 1", got)
	}

	repo.InvalidateColumnCache("orders")
	pool.columns["currency"] = true
	if exists, known := repo.columnExists(t.Context(), "orders", "currency"); !exists || !known {
		t.Fatalf("column after invalidation: exists = %v, known = %v", exists, known)
	}
	if got := len(pool.querySQL); got != 2 {
		t.Fatalf("catalogue queries after invalidation = %d, want 2", got)
	}
}

func TestEntityColumnMetadataDiscardsLookupStartedBeforeInvalidation(t *testing.T) {
	cache := tableColumnCache{}
	now := time.Now()
	_, generation := cache.load("orders", now)
	cache.invalidate("orders")
	cache.store("orders", newTableColumnMetadata([]string{"total"}, now.Add(time.Minute)), generation)
	if entry, _ := cache.load("orders", now); entry != nil {
		t.Fatal("a lookup from before invalidation repopulated the cache")
	}
}

func TestSchemaQualifiedMetadataAndResolveTable(t *testing.T) {
	schema, bare, qualified := splitQualifiedTable("commerce.orders")
	if !qualified || schema != "commerce" || bare != "orders" {
		t.Fatalf("splitQualifiedTable(commerce.orders) = (%q, %q, %v)", schema, bare, qualified)
	}
	_, barePublic, qualifiedPublic := splitQualifiedTable("orders")
	if qualifiedPublic || barePublic != "orders" {
		t.Fatalf("splitQualifiedTable(orders) = (%q, %v)", barePublic, qualifiedPublic)
	}
}
