package repository

import (
	"fmt"
	"strings"
	"testing"
)

func TestGroupedEntityPageSQL(t *testing.T) {
	expr := entityGroupExpr("status")
	if expr != "COALESCE(NULLIF(status::text, ''), 'Ungrouped')" {
		t.Fatalf("expr = %s", expr)
	}
	if got := resolveEntityGroupExpr(false, true, false, "country"); got != "COALESCE(NULLIF((metadata->>'country'), ''), 'Ungrouped')" {
		t.Fatalf("metadata fallback expr = %s", got)
	}
	if got := resolveEntityGroupExpr(false, false, true, "country"); got != "COALESCE(NULLIF((raw_payload->>'country'), ''), 'Ungrouped')" {
		t.Fatalf("raw_payload fallback expr = %s", got)
	}
	if capGroupPageLimit(1000) != maxGroupCardinality {
		t.Fatalf("cap = %d", capGroupPageLimit(1000))
	}
	count := groupedCountSQL(expr, "products", "WHERE company_id = $1")
	if count == "" || count[:12] != "SELECT count" {
		t.Fatalf("count = %s", count)
	}
	keys := groupedKeysSQL(expr, "products", "WHERE company_id = $1", true, 2)
	if keys == "" || keys[len(keys)-3:] != "ASC" {
		t.Fatalf("keys = %s", keys)
	}
	items := groupedItemsSQL("id, name", expr, "products", "WHERE company_id = $1", 2, "s.id ASC", "id ASC")
	for _, want := range []string{
		"row_number() OVER (PARTITION BY " + expr + " ORDER BY id ASC) AS _group_rank",
		"s._group_key = ANY($2) AND s._group_rank <= $3",
		fmt.Sprintf("LIMIT %d", maxGroupedItemRows),
	} {
		if !strings.Contains(items, want) {
			t.Fatalf("grouped items sql must bound its rows (%q missing): %s", want, items)
		}
	}
}
