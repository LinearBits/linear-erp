package seed

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEndOfDaySnapshotSeedMatchesSession(t *testing.T) {
	root := t.TempDir()
	session := map[string]any{
		"id": "session-1", "tenant_id": "tenant-1", "company_id": "company-1", "register_id": "register-1",
		"status": "closed", "closed_at": "2026-05-24T23:30:00-05:00",
		"opening_balance": 100, "closing_balance": nil, "expected_balance": nil, "variance": nil,
		"total_sales": 0, "total_refunds": nil, "total_cash": 0, "total_card": 0,
	}
	snapshot := map[string]any{
		"id": "snapshot-1", "tenant_id": "tenant-1", "company_id": "company-1", "register_id": "register-1",
		"session_id": "session-1", "snapshot_date": "2026-05-25",
		"total_sales": 0, "total_refunds": 0, "total_cash": 0, "total_card": 0,
		"raw_payload": map[string]any{
			"opening_balance": 100, "closing_balance": nil, "expected_balance": nil,
			"variance": nil, "drawer_uncounted": true,
		},
	}
	write := func(file string, rows []map[string]any) {
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		writeScopedSeedFile(t, root, file, string(data))
	}
	write("pos/cashier_sessions.json", []map[string]any{session})
	write("pos/end_of_day_snapshots.json", []map[string]any{snapshot})
	if err := validateEndOfDaySnapshots(root, "development"); err != nil {
		t.Fatalf("valid snapshot: %v", err)
	}
	snapshot["total_sales"] = 4820.5
	write("pos/end_of_day_snapshots.json", []map[string]any{snapshot})
	if err := validateEndOfDaySnapshots(root, "development"); err == nil || !strings.Contains(err.Error(), "total_sales differs") {
		t.Fatalf("mismatched totals: %v", err)
	}
	snapshot["total_sales"] = 0
	snapshot["snapshot_date"] = "2026-05-24"
	write("pos/end_of_day_snapshots.json", []map[string]any{snapshot})
	if err := validateEndOfDaySnapshots(root, "development"); err == nil || !strings.Contains(err.Error(), "date must match") {
		t.Fatalf("mismatched UTC date: %v", err)
	}

	// The day is the company's, not UTC's: 23:30 at UTC-5 is 04:30 UTC on the
	// 25th and 07:30 on the 25th in Cairo, but still the 24th in Bogota.
	write("tenant/companies.json", []map[string]any{{"id": "company-1", "timezone": "America/Bogota"}})
	if err := validateEndOfDaySnapshots(root, "development"); err != nil {
		t.Fatalf("snapshot dated by the company's day: %v", err)
	}
	snapshot["snapshot_date"] = "2026-05-25"
	write("pos/end_of_day_snapshots.json", []map[string]any{snapshot})
	if err := validateEndOfDaySnapshots(root, "development"); err == nil || !strings.Contains(err.Error(), "date must match") {
		t.Fatalf("UTC date in a company west of UTC: %v", err)
	}
	// A zone name nobody knows reads as UTC, as the database guard does.
	write("tenant/companies.json", []map[string]any{{"id": "company-1", "timezone": "Mars/Olympus"}})
	if err := validateEndOfDaySnapshots(root, "development"); err != nil {
		t.Fatalf("unknown zone reads as UTC: %v", err)
	}
}
