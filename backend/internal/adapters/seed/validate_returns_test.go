package seed

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReturnSeedRejectsDuplicateRefundAndQuantity(t *testing.T) {
	root := t.TempDir()
	sale := map[string]any{
		"id": "sale-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"sale_date": "2026-01-01T00:00:00Z", "total": 100,
		"items": []any{map[string]any{"product_id": "product-1", "quantity": 1}},
	}
	writeRows := func(file string, rows ...map[string]any) {
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		writeScopedSeedFile(t, root, file, string(data))
	}
	writeRows("pos/sales.json", sale)
	first := map[string]any{
		"id": "return-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"sale_id": "sale-1", "status": "completed", "subtotal": 100,
		"tax": 0, "restocking_fee": 0, "total": 100,
		"return_date": "2026-01-02T00:00:00Z", "returned_at": "2026-01-02T00:00:00Z",
		"items": []any{map[string]any{"product_id": "product-1", "quantity_returned": 1}},
	}
	writeRows("pos/returns.json", first)
	if err := validateReturnSeedContract(root, "development"); err != nil {
		t.Fatalf("valid return: %v", err)
	}
	second := map[string]any{
		"id": "return-2", "tenant_id": "tenant-1", "company_id": "company-1",
		"sale_id": "sale-1", "status": "completed", "subtotal": 100,
		"tax": 0, "restocking_fee": 0, "total": 100,
		"return_date": "2026-01-03T00:00:00Z", "returned_at": "2026-01-03T00:00:00Z",
		"items": []any{map[string]any{"product_id": "product-1", "quantity_returned": 1}},
	}
	writeRows("pos/returns.json", first, second)
	if err := validateReturnSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "refunds exceed") {
		t.Fatalf("duplicate refund: %v", err)
	}
	second["total"], second["subtotal"] = 0, 0
	writeRows("pos/returns.json", first, second)
	if err := validateReturnSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "more product-1 than sold") {
		t.Fatalf("duplicate unit: %v", err)
	}
	delete(second, "returned_at")
	writeRows("pos/returns.json", second)
	if err := validateReturnSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "returned_at") {
		t.Fatalf("missing timestamp: %v", err)
	}
}

func TestVoidedReturnSeedRequiresFinancialReversal(t *testing.T) {
	root := t.TempDir()
	write := func(file string, rows ...map[string]any) {
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		writeScopedSeedFile(t, root, file, string(data))
	}
	scope := map[string]any{"tenant_id": "tenant-1", "company_id": "company-1"}
	sale := map[string]any{"id": "sale-1", "tenant_id": scope["tenant_id"], "company_id": scope["company_id"], "sale_date": "2026-01-01T00:00:00Z", "total": 100, "items": []any{map[string]any{"product_id": "product-1", "quantity": 1}}}
	ret := map[string]any{"id": "return-1", "tenant_id": scope["tenant_id"], "company_id": scope["company_id"], "sale_id": "sale-1", "status": "completed", "subtotal": 100, "tax": 0, "restocking_fee": 0, "total": 100, "return_date": "2026-01-02T00:00:00Z", "returned_at": "2026-01-02T00:00:00Z", "voided": true, "voided_at": "2026-01-03T00:00:00Z", "items": []any{map[string]any{"product_id": "product-1", "quantity_returned": 1}}}
	cash := map[string]any{"id": "cash-1", "tenant_id": scope["tenant_id"], "company_id": scope["company_id"], "reference_type": "return", "reference_id": "return-1", "movement_type": "refund", "amount": 100}
	journal := map[string]any{"id": "journal-1", "tenant_id": scope["tenant_id"], "company_id": scope["company_id"], "reference_type": "return", "reference_id": "return-1", "status": "posted"}
	write("pos/sales.json", sale)
	write("pos/returns.json", ret)
	write("pos/cash_movements.json", cash)
	if err := validateReturnSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "pays a voided return") {
		t.Fatalf("active cash movement: %v", err)
	}
	cash["deleted_at"] = "2026-01-03T00:00:00Z"
	write("pos/cash_movements.json", cash)
	write("finance/journals.json", journal)
	if err := validateReturnSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "posted reversal") {
		t.Fatalf("unreversed journal: %v", err)
	}
	journal["status"] = "reversed"
	write("finance/journals.json", journal, map[string]any{"id": "journal-2", "tenant_id": scope["tenant_id"], "company_id": scope["company_id"], "reference_type": "journal", "reference_id": "journal-1", "journal_type": "reversal", "status": "posted"})
	if err := validateReturnSeedContract(root, "development"); err != nil {
		t.Fatalf("voided return with financial reversal: %v", err)
	}
}
