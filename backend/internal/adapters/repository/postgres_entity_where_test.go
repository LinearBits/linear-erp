package repository

import (
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestBuildWhereClauseDeletedFlags(t *testing.T) {
	t.Run("default excludes deleted rows", func(t *testing.T) {
		whereSQL, args, err := buildWhereClause("product", map[string]any{"company_id": "c1"}, 1)
		if err != nil {
			t.Fatalf("buildWhereClause failed: %v", err)
		}
		if !strings.Contains(whereSQL, "deleted_at IS NULL") {
			t.Fatalf("expected deleted_at IS NULL in where clause, got: %s", whereSQL)
		}
		if strings.Contains(whereSQL, "include_deleted") || strings.Contains(whereSQL, "only_deleted") {
			t.Fatalf("internal deleted flags leaked into SQL: %s", whereSQL)
		}
		if len(args) != 1 || args[0] != "c1" {
			t.Fatalf("unexpected args: %#v", args)
		}
	})

	t.Run("include_deleted omits deleted constraint", func(t *testing.T) {
		whereSQL, args, err := buildWhereClause("product", map[string]any{
			"company_id":      "c1",
			"include_deleted": true,
		}, 1)
		if err != nil {
			t.Fatalf("buildWhereClause failed: %v", err)
		}
		if strings.Contains(whereSQL, "deleted_at IS NULL") || strings.Contains(whereSQL, "deleted_at IS NOT NULL") {
			t.Fatalf("expected no deleted_at constraint when include_deleted=true, got: %s", whereSQL)
		}
		if strings.Contains(whereSQL, "include_deleted") || strings.Contains(whereSQL, "only_deleted") {
			t.Fatalf("internal deleted flags leaked into SQL: %s", whereSQL)
		}
		if len(args) != 1 || args[0] != "c1" {
			t.Fatalf("unexpected args: %#v", args)
		}
	})

	t.Run("only_deleted constrains deleted rows", func(t *testing.T) {
		whereSQL, args, err := buildWhereClause("product", map[string]any{
			"company_id":   "c1",
			"only_deleted": true,
		}, 1)
		if err != nil {
			t.Fatalf("buildWhereClause failed: %v", err)
		}
		if !strings.Contains(whereSQL, "deleted_at IS NOT NULL") {
			t.Fatalf("expected deleted_at IS NOT NULL in where clause, got: %s", whereSQL)
		}
		if strings.Contains(whereSQL, "include_deleted") || strings.Contains(whereSQL, "only_deleted") {
			t.Fatalf("internal deleted flags leaked into SQL: %s", whereSQL)
		}
		if len(args) != 1 || args[0] != "c1" {
			t.Fatalf("unexpected args: %#v", args)
		}
	})
}

func TestBuildWhereClausePlatformCatalogsIncludeGlobalRows(t *testing.T) {
	for _, entity := range []string{"unitofmeasure", "roletemplate", "tasktemplate"} {
		t.Run(entity, func(t *testing.T) {
			whereSQL, args, err := buildWhereClause(entity, map[string]any{
				"tenant_id":  "00000000-0000-4000-8000-00000000000b",
				"company_id": "company-a",
			}, 1)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(whereSQL, "tenant_id IS NULL") || !strings.Contains(whereSQL, "company_id IS NULL") {
				t.Fatalf("platform catalog excluded from list: %s", whereSQL)
			}
			if len(args) != 2 {
				t.Fatalf("unexpected args: %v", args)
			}
		})
	}
}

func TestBuildWhereClauseProductBarcodeIncludesBarcodesArray(t *testing.T) {
	whereSQL, args, err := buildWhereClauseForEntity("Product", map[string]any{
		"company_id": "c1",
		"barcode":    "6223000433003",
	}, 1)
	if err != nil {
		t.Fatalf("buildWhereClauseForEntity failed: %v", err)
	}
	if !strings.Contains(whereSQL, "ANY(COALESCE(barcodes") {
		t.Fatalf("expected barcodes array match in SQL, got: %s", whereSQL)
	}
	if !strings.Contains(whereSQL, "packaging->>'package_barcode'") {
		t.Fatalf("expected packaging package_barcode match in SQL, got: %s", whereSQL)
	}
	if len(args) != 2 || args[1] != "6223000433003" {
		t.Fatalf("unexpected args: %#v", args)
	}
}

func TestBuildWhereClauseProductBarcodeAndCategory(t *testing.T) {
	whereSQL, args, err := buildWhereClauseForEntity("Product", map[string]any{
		"company_id":  "c1",
		"barcode":     "6223000433003",
		"category_id": "cat-1",
	}, 1)
	if err != nil {
		t.Fatalf("buildWhereClauseForEntity failed: %v", err)
	}
	if !strings.Contains(whereSQL, "ANY(COALESCE(barcodes") {
		t.Fatalf("expected barcodes array match in SQL, got: %s", whereSQL)
	}
	if !strings.Contains(whereSQL, "category_id = $") {
		t.Fatalf("expected category filter in SQL, got: %s", whereSQL)
	}
	if len(args) != 3 {
		t.Fatalf("unexpected args: %#v", args)
	}
}

// A JSON path key is written into the SQL as it is, so only the exact
// column->>'key' form on a non-secret column is accepted.
func TestBuildWhereClauseJSONPathKeys(t *testing.T) {
	whereSQL, args, err := buildWhereClause("pricehistory", map[string]any{"metadata->>'product_id'": "p1"}, 1)
	if err != nil {
		t.Fatalf("a well-formed json path filter failed: %v", err)
	}
	if !strings.Contains(whereSQL, "metadata->>'product_id' = $1") || len(args) != 1 || args[0] != "p1" {
		t.Fatalf("unexpected where clause: %s %#v", whereSQL, args)
	}
	for _, key := range []string{
		"metadata->>'product_id", // unbalanced quote
		"metadata->>product_id",  // a column, not a key
		"metadata->>''product_id'",
		"metadata->>'a'->>'b'",
		"metadata ->>'a'",
		"token->>'a'", // secret column
	} {
		_, _, err := buildWhereClause("pricehistory", map[string]any{key: "x"}, 1)
		if err == nil {
			t.Errorf("expected %q to be refused", key)
			continue
		}
		if !apperr.IsBadRequest(err) {
			t.Errorf("%q is client input and must be a bad request, got %v", key, err)
		}
	}
}
