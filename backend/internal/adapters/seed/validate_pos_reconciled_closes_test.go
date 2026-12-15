package seed

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidatePOSReconciledCloses(t *testing.T) {
	root := t.TempDir()
	posDir := filepath.Join(root, "development", "pos")
	if err := os.MkdirAll(posDir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, rows any) {
		t.Helper()
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(posDir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	session := map[string]any{
		"id": "session-1", "closed_at": "2026-01-01T12:00:00Z",
		"opening_balance": 100.0, "expected_balance": 115.0,
		"closing_balance": 115.0, "variance": 0.0,
		"total_cash": 15.0, "total_card": 5.0, "total_mobile": 0.0,
		"total_other": 0.0, "total_sales": 20.0, "total_refunds": 0.0,
		"total_transactions": 1, "cash_in": 0.0, "cash_out": 0.0,
		"raw_payload": map[string]any{"local_dev_close_reconciliation_original": map[string]any{}},
	}
	write("cashier_sessions.json", []any{session})
	write("sales.json", []any{map[string]any{
		"id": "sale-1", "session_id": "session-1", "status": "completed",
		"sale_date": "2026-01-01T11:00:00Z", "total": 20.0, "payment_method": "split",
	}})
	write("payments.json", []any{
		map[string]any{"reference_type": "sale", "reference_id": "sale-1", "payment_type": "sale_payment", "payment_method": "cash", "status": "completed", "direction": "in", "amount": 15.0},
		map[string]any{"reference_type": "sale", "reference_id": "sale-1", "payment_type": "sale_payment", "payment_method": "card", "status": "completed", "direction": "in", "amount": 5.0},
	})
	if err := validatePOSReconciledCloses(root, "development"); err != nil {
		t.Fatal(err)
	}
	session["expected_balance"] = 116.0
	write("cashier_sessions.json", []any{session})
	if err := validatePOSReconciledCloses(root, "development"); err == nil || !strings.Contains(err.Error(), "expected_balance differs") {
		t.Fatalf("expected a ledger mismatch, got %v", err)
	}
}
