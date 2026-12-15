package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

func TestEntityColumns(t *testing.T) {
	registry := entityregistry.NewRegistry()
	registry.Register(entityregistry.EntityDefinition{Name: "product", TableName: "products"})
	registry.Register(entityregistry.EntityDefinition{Name: "auditentry", Schema: "audit", TableName: "entries"})
	previous := entityregistry.DefaultRegistry()
	entityregistry.SetDefaultRegistryForTest(registry)
	t.Cleanup(func() { entityregistry.SetDefaultRegistryForTest(previous) })

	var table any
	repo := New(&dashMockPool{queryFunc: func(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
		if !strings.Contains(sql, "pg_attribute") || len(args) != 1 {
			t.Fatalf("unexpected query %q %v", sql, args)
		}
		table = args[0]
		return &dashMockRows{rows: [][]any{
			{"name", "text", "S"}, {"sku", "character varying", "S"}, {"price", "numeric", "N"}, {"stock", "integer", "N"},
			{"is_active", "boolean", "B"}, {"id", "uuid", "U"}, {"created_at", "timestamp with time zone", "D"},
			{"expiry", "date", "D"}, {"opens_at", "time without time zone", "D"},
			{"raw_payload", "jsonb", "U"}, {"notes", "json", "U"}, {"tags", "text[]", "A"}, {"validity", "tstzrange", "R"},
		}}, nil
	}})
	columns, err := repo.EntityColumns(context.Background(), "Product")
	if err != nil || table != "products" {
		t.Fatalf("columns of %v: %v", table, err)
	}
	for name, want := range map[string][3]bool{
		// scalar, number, day
		"name": {true, false, false}, "sku": {true, false, false}, "price": {true, true, false}, "stock": {true, true, false},
		"is_active": {true, false, false}, "id": {true, false, false}, "created_at": {true, false, true},
		"expiry": {true, false, true}, "opens_at": {true, false, false},
		"raw_payload": {false, false, false}, "notes": {false, false, false}, "tags": {false, false, false}, "validity": {false, false, false},
	} {
		column, ok := columns[name]
		if got := [3]bool{column.Scalar(), column.Number(), column.Day()}; !ok || got != want {
			t.Errorf("%s (%+v): scalar, number, day = %v, want %v", name, column, got, want)
		}
	}

	if _, err := repo.EntityColumns(context.Background(), "audit_entry"); err != nil || table != "audit.entries" {
		t.Fatalf("columns of %v: %v, want the schema-qualified table", table, err)
	}
	if _, err := repo.EntityColumns(context.Background(), "NoSuchEntity"); err == nil {
		t.Fatal("an entity without a table has no columns to answer")
	}
	if _, err := New(nil).EntityColumns(context.Background(), "Product"); err == nil {
		t.Fatal("no database, no columns")
	}
	empty := New(&dashMockPool{queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) { return &dashMockRows{}, nil }})
	if _, err := empty.EntityColumns(context.Background(), "Product"); err == nil {
		t.Fatal("a table that is not there must not read as a table with no columns")
	}
}
