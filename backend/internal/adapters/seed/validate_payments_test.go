package seed

import (
	"strings"
	"testing"
)

func TestPaymentSeedContractRequiresDateAndScopedSale(t *testing.T) {
	root := t.TempDir()
	writeScopedSeedFile(t, root, "pos/sales.json", `[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-2"}]`)
	writeScopedSeedFile(t, root, paymentSeedFile, `[{
		"id":"payment-1","tenant_id":"tenant-1","company_id":"company-1","status":"completed","amount":10,
		"reference_type":"sale","reference_id":"sale-1"
	}]`)
	if err := validatePaymentSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "payment date") {
		t.Fatalf("expected completed date failure, got %v", err)
	}
	writeScopedSeedFile(t, root, paymentSeedFile, `[{
		"id":"payment-1","tenant_id":"tenant-1","company_id":"company-1","status":"completed","amount":10,
		"paid_at":"2026-01-01T00:00:00Z","reference_type":"sale","reference_id":"sale-1"
	}]`)
	if err := validatePaymentSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "unresolved sale") {
		t.Fatalf("expected sale scope failure, got %v", err)
	}
	writeScopedSeedFile(t, root, "pos/sales.json", `[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1"}]`)
	if err := validatePaymentSeedContract(root, "development"); err != nil {
		t.Fatalf("valid payment seed: %v", err)
	}
}

func TestPaymentSeedContractRejectsUnallocatedSplitMethod(t *testing.T) {
	root := t.TempDir()
	writeScopedSeedFile(t, root, "pos/sales.json", `[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1"}]`)
	writeScopedSeedFile(t, root, paymentSeedFile, `[{
		"id":"payment-1","tenant_id":"tenant-1","company_id":"company-1","status":"completed","amount":10,
		"paid_at":"2026-01-01T00:00:00Z","reference_type":"sale","reference_id":"sale-1",
		"payment_type":"sale_payment","payment_method":"split"
	}]`)
	if err := validatePaymentSeedContract(root, "development"); err == nil || !strings.Contains(err.Error(), "allocated sale tender") {
		t.Fatalf("expected split tender failure, got %v", err)
	}
}
