package seed

import (
	"testing"
)

func TestClearServiceCreatedByIDs(t *testing.T) {
	records := []map[string]any{
		{"created_by_id": "service_seed"},
		{"created_by_id": "user-1"},
	}
	clearServiceCreatedByIDs(records)
	if records[0]["created_by_id"] != nil {
		t.Fatalf("service created_by_id = %v", records[0]["created_by_id"])
	}
	if records[1]["created_by_id"] != "user-1" {
		t.Fatalf("user created_by_id = %v", records[1]["created_by_id"])
	}
}

func TestStripSeedMetadataKeys(t *testing.T) {
	records := []map[string]any{{"name": "Tea", "_comment": "seed"}}
	stripSeedMetadataKeys(records)
	if _, ok := records[0]["_comment"]; ok {
		t.Fatal("expected metadata key to be stripped")
	}
	if records[0]["name"] != "Tea" {
		t.Fatalf("name = %v", records[0]["name"])
	}
}

func TestSeedUpsertHelpers(t *testing.T) {
	if quoteSeedIdent(`na"me`) != `"na""me"` {
		t.Fatalf("quoteSeedIdent = %q", quoteSeedIdent(`na"me`))
	}
	got := moveSeedIDFirst([]string{"name", "id", "sku"})
	if len(got) != 3 || got[0] != "id" || got[1] != "name" || got[2] != "sku" {
		t.Fatalf("moveSeedIDFirst = %#v", got)
	}
	quoted, placeholders, updates := seedUpsertFragments([]string{"id", "name"})
	if quoted[0] != `"id"` || placeholders[1] != "$2" || updates[0] != `"name" = EXCLUDED."name"` {
		t.Fatalf("seedUpsertFragments = %#v %#v %#v", quoted, placeholders, updates)
	}
}
