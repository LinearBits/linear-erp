package seed

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCashierSessionSeedPreservesUncountedDrawer(t *testing.T) {
	root := isolatedSeedDir(t)
	row := map[string]any{
		"id": "session-1", "status": "closed", "register_id": "register-1",
		"opened_at": "2026-01-01T10:00:00Z", "closed_at": "2026-01-01T11:00:00Z",
		"opening_balance": 0, "closing_balance": nil, "variance": nil, "total_cash": 0,
	}
	write := func() {
		data, err := json.Marshal([]map[string]any{row})
		if err != nil {
			t.Fatal(err)
		}
		writeScopedSeedFile(t, root, "pos/cashier_sessions.json", string(data))
	}
	write()
	if err := validateReturnsAndCash(root, "development"); err != nil {
		t.Fatalf("valid uncounted session: %v", err)
	}
	row["variance"] = 0
	write()
	if err := validateReturnsAndCash(root, "development"); err == nil || !strings.Contains(err.Error(), "uncounted drawer") {
		t.Fatalf("false zero variance: %v", err)
	}
	row["variance"] = nil
	row["closed_at"] = "2026-01-01T09:00:00Z"
	write()
	if err := validateReturnsAndCash(root, "development"); err == nil || !strings.Contains(err.Error(), "closed_at must follow") {
		t.Fatalf("backwards close: %v", err)
	}
	row["closed_at"] = "2026-01-01T11:00:00Z"
	row["closing_balance"] = 100
	row["expected_balance"] = 100.5
	row["variance"] = 0
	write()
	if err := validateReturnsAndCash(root, "development"); err == nil || !strings.Contains(err.Error(), "counted variance") {
		t.Fatalf("incorrect counted variance: %v", err)
	}
	row["variance"] = -0.5
	write()
	if err := validateReturnsAndCash(root, "development"); err != nil {
		t.Fatalf("valid counted variance: %v", err)
	}
	row["expected_balance"] = nil
	row["variance"] = 0
	write()
	if err := validateReturnsAndCash(root, "development"); err == nil || !strings.Contains(err.Error(), "saved expected_balance") {
		t.Fatalf("variance without expected balance: %v", err)
	}
}
