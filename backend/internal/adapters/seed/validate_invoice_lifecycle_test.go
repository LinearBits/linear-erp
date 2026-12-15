package seed

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInvoiceSeedRequiresScopedPartyAndPaidLifecycle(t *testing.T) {
	root := t.TempDir()
	writeScopedSeedFile(t, root, "crm/customers.json", `[{"id":"customer-1","tenant_id":"tenant-1","company_id":"company-1"}]`)
	invoice := map[string]any{
		"id": "invoice-1", "tenant_id": "tenant-1", "company_id": "company-1",
		"customer_id": "customer-1", "invoice_type": "sales", "invoice_number": "INV-1",
		"status": "paid", "currency": "EGP", "subtotal": 10, "tax": 0, "discount": 0,
		"total": 10, "amount_paid": 10, "balance_due": 0,
		"created_at": "2026-01-01T00:00:00Z",
	}
	write := func() {
		data, err := json.Marshal([]map[string]any{invoice})
		if err != nil {
			t.Fatal(err)
		}
		writeScopedSeedFile(t, root, "finance/invoices.json", string(data))
	}
	write()
	if err := validateInvoicesAndPayments(root, "development"); err == nil || !strings.Contains(err.Error(), "invoice_date") {
		t.Fatalf("missing issue date: %v", err)
	}
	invoice["invoice_date"], invoice["issued_at"] = "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"
	write()
	if err := validateInvoicesAndPayments(root, "development"); err == nil || !strings.Contains(err.Error(), "paid_at") {
		t.Fatalf("missing paid date: %v", err)
	}
	invoice["paid_at"] = "2026-01-02T00:00:00Z"
	write()
	if err := validateInvoicesAndPayments(root, "development"); err != nil {
		t.Fatalf("valid paid invoice: %v", err)
	}
	invoice["balance_due"] = 1
	write()
	if err := validateInvoicesAndPayments(root, "development"); err == nil || !strings.Contains(err.Error(), "amount_paid plus balance_due") {
		t.Fatalf("invalid settlement: %v", err)
	}
	invoice["balance_due"] = 0
	writeScopedSeedFile(t, root, "crm/customers.json", `[{"id":"customer-1","tenant_id":"tenant-1","company_id":"company-2"}]`)
	write()
	if err := validateInvoicesAndPayments(root, "development"); err == nil || !strings.Contains(err.Error(), "outside its company") {
		t.Fatalf("wrong company customer: %v", err)
	}
}
