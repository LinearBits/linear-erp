package seed

import "testing"

func TestSeedFileSkipReason(t *testing.T) {
	if got := seedFileSkipReason(false, 0); got != "file not found" {
		t.Fatalf("got %q", got)
	}
	if got := seedFileSkipReason(true, 0); got != "file found but empty" {
		t.Fatalf("got %q", got)
	}
}

func TestPrepareEmployeeRecordsForSeed(t *testing.T) {
	records := []map[string]any{
		{"user_id": "u1", "pos_pin_hash": "old"},
		{"user_id": ""},
	}
	prepareEmployeeRecordsForSeed(records, "hashed")
	if records[0]["user_id"] != nil {
		t.Fatalf("expected user_id cleared, got %#v", records[0]["user_id"])
	}
	if records[0]["pos_pin_hash"] != "hashed" {
		t.Fatalf("expected the dev PIN hash: %#v", records[0])
	}
	if _, ok := records[0]["pin_hash"]; ok {
		t.Fatalf("employees has no pin_hash column: %#v", records[0])
	}
	if records[1]["pos_pin_hash"] != "hashed" {
		t.Fatalf("expected empty user_id row to still receive pin hash")
	}
}

func TestPrepareEmployeeSeedPINSkipsOtherFiles(t *testing.T) {
	records := []map[string]any{{"user_id": "u1"}}
	if err := prepareEmployeeSeedPIN("catalog/products.json", DefaultSeedProfile, records); err != nil {
		t.Fatal(err)
	}
	if records[0]["user_id"] != "u1" {
		t.Fatalf("non-employee files must stay untouched")
	}
}
