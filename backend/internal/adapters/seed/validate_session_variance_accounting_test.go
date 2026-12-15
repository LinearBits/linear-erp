package seed

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSessionVarianceSeedRequiresPostedAccounting(t *testing.T) {
	root := t.TempDir()
	write := func(file string, rows []map[string]any) {
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		writeScopedSeedFile(t, root, file, string(data))
	}
	write("pos/cashier_sessions.json", []map[string]any{{
		"id": "session-1", "tenant_id": "tenant-1", "company_id": "company-1", "variance": -0.5,
	}})
	write("pos/cash_movements.json", []map[string]any{{
		"id": "movement-1", "reference_type": "session_variance", "reference_id": "session-1",
	}})
	journal := map[string]any{
		"id": "journal-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"reference_type": "pos_session_variance", "reference_id": "session-1", "status": "posted",
		"total_debit": 0.5, "total_credit": 0.5,
	}
	write("finance/journals.json", []map[string]any{journal})
	write("finance/posting_accounts.json", []map[string]any{
		{"tenant_id": "tenant-1", "company_id": "company-1", "symbol": "cash", "account_id": "cash-account"},
		{"tenant_id": "tenant-1", "company_id": "company-1", "symbol": "cash_over_short", "account_id": "short-account"},
	})
	lines := []map[string]any{
		{"journal_id": "journal-1", "tenant_id": "tenant-1", "company_id": "company-1", "account_id": "short-account", "debit": 0.5, "credit": 0, "status": "posted"},
		{"journal_id": "journal-1", "tenant_id": "tenant-1", "company_id": "company-1", "account_id": "cash-account", "debit": 0, "credit": 0.5, "status": "posted"},
	}
	write("finance/transaction_ledgers.json", lines)
	if err := validateSessionVarianceAccounting(root, "development"); err != nil {
		t.Fatalf("valid variance accounting: %v", err)
	}
	write("finance/journals.json", nil)
	if err := validateSessionVarianceAccounting(root, "development"); err == nil || !strings.Contains(err.Error(), "requires one cash movement and one journal") {
		t.Fatalf("missing journal: %v", err)
	}
}
