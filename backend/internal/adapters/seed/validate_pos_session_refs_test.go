package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidatePOSSessionRegisters(t *testing.T) {
	root := t.TempDir()
	posDir := filepath.Join(root, "development", "pos")
	if err := os.MkdirAll(posDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(posDir, "cashier_sessions.json"), []byte(`[{"id":"session-1","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","opened_at":"2026-09-03T09:00:00Z","closed_at":"2026-09-03T18:00:00Z"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	salesFile := filepath.Join(posDir, "sales.json")
	if err := os.WriteFile(salesFile, []byte(`[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1","session_id":"session-1","register_id":"register-2","sale_date":"2026-09-03T12:00:00Z"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSSessionRegisters(root, "development"); err == nil || !strings.Contains(err.Error(), "register_id") {
		t.Fatalf("expected session/register mismatch, got %v", err)
	}
	if err := os.WriteFile(salesFile, []byte(`[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1","session_id":"session-1","register_id":"register-1","sale_date":"2026-09-03T12:00:00Z","created_at":"2026-09-03T19:00:00Z"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSSessionRegisters(root, "development"); err != nil {
		t.Fatalf("matching session register: %v", err)
	}
	if err := os.WriteFile(salesFile, []byte(`[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1","session_id":"session-1","register_id":"register-1","sale_date":"2026-09-03T18:01:00Z"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSSessionRegisters(root, "development"); err == nil || !strings.Contains(err.Error(), "outside session") {
		t.Fatalf("expected sale after close to be rejected, got %v", err)
	}
}

func TestValidatePOSLedgerSaleRefs(t *testing.T) {
	root := t.TempDir()
	posDir := filepath.Join(root, "development", "pos")
	if err := os.MkdirAll(posDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(posDir, "sales.json"), []byte(`[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	ledgersFile := filepath.Join(posDir, "cashier_ledgers.json")
	if err := os.WriteFile(ledgersFile, []byte(`[{"id":"ledger-1","transaction_type":"sale","transaction_id":"missing","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSLedgerSaleRefs(root, "development"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected missing sale, got %v", err)
	}
	if err := os.WriteFile(ledgersFile, []byte(`[{"id":"ledger-1","transaction_type":"sale","transaction_id":"sale-1","tenant_id":"tenant-1","company_id":"company-2","register_id":"register-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSLedgerSaleRefs(root, "development"); err == nil || !strings.Contains(err.Error(), "company_id") {
		t.Fatalf("expected company mismatch, got %v", err)
	}
	if err := os.WriteFile(ledgersFile, []byte(`[{"id":"ledger-1","transaction_type":"sale","transaction_id":"sale-1","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-2"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSLedgerSaleRefs(root, "development"); err == nil || !strings.Contains(err.Error(), "session_id") {
		t.Fatalf("expected session mismatch, got %v", err)
	}
	if err := os.WriteFile(ledgersFile, []byte(`[{"id":"ledger-1","transaction_type":"sale","transaction_id":"sale-1","tenant_id":"tenant-1","company_id":"company-1","register_id":"register-1","session_id":"session-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSLedgerSaleRefs(root, "development"); err != nil {
		t.Fatalf("matching sale reference: %v", err)
	}
	if err := os.WriteFile(ledgersFile, []byte(`[{"id":"ledger-1","transaction_type":"sale","tenant_id":"tenant-1","company_id":"company-1"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSLedgerSaleRefs(root, "development"); err == nil || !strings.Contains(err.Error(), "source_reconciliation_note") {
		t.Fatalf("expected missing reconciliation note, got %v", err)
	}
	if err := os.WriteFile(ledgersFile, []byte(`[{"id":"ledger-1","transaction_type":"sale","tenant_id":"tenant-1","company_id":"company-1","source_reconciliation_note":"Source sale was not imported"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validatePOSLedgerSaleRefs(root, "development"); err != nil {
		t.Fatalf("documented missing sale reference: %v", err)
	}
}
