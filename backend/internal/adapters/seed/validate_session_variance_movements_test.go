package seed

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSessionVarianceMovementSeedMatchesCountedClose(t *testing.T) {
	root := t.TempDir()
	session := map[string]any{
		"id": "session-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"register_id": "register-1", "cashier_id": "cashier-1", "status": "closed",
		"closing_balance": 99.5, "variance": -0.5,
	}
	movement := map[string]any{
		"id": "movement-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"register_id": "register-1", "cashier_id": "cashier-1", "session_id": "session-1",
		"reference_type": "session_variance", "reference_id": "session-1",
		"movement_type": "shortage", "amount": 0.5,
	}
	write := func(file string, rows []map[string]any) {
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		writeScopedSeedFile(t, root, file, string(data))
	}
	write("pos/cashier_sessions.json", []map[string]any{session})
	write("pos/cash_movements.json", []map[string]any{movement})
	if err := validateSessionVarianceMovements(root, "development"); err != nil {
		t.Fatalf("valid movement: %v", err)
	}
	movement["amount"] = 1
	write("pos/cash_movements.json", []map[string]any{movement})
	if err := validateSessionVarianceMovements(root, "development"); err == nil || !strings.Contains(err.Error(), "differs from counted close") {
		t.Fatalf("wrong amount: %v", err)
	}
	movement["amount"] = 0.5
	movement["reference_id"] = "different-session"
	write("pos/cash_movements.json", []map[string]any{movement})
	if err := validateSessionVarianceMovements(root, "development"); err == nil || !strings.Contains(err.Error(), "outside its cashier session") {
		t.Fatalf("wrong source: %v", err)
	}
}
