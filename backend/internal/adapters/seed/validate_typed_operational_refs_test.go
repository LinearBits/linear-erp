package seed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateTypedOperationalReferences(t *testing.T) {
	dir := t.TempDir()
	write := func(file, body string) {
		t.Helper()
		path := filepath.Join(dir, "development", file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pos/sales_orders.json", `[{"id":"so-1","tenant_id":"tenant-1","company_id":"company-1"}]`)
	write("inventory/stock_reservations.json", `[{"id":"res-1","tenant_id":"tenant-1","company_id":"company-1","reference_type":"sales_order","reference_id":"so-1"}]`)
	if err := validateTypedOperationalReferences(dir, "development"); err != nil {
		t.Fatalf("matching order reference: %v", err)
	}

	write("inventory/stock_reservations.json", `[{"id":"res-1","tenant_id":"tenant-1","company_id":"company-1","reference_type":"sales_order","reference_id":"missing"}]`)
	if err := validateTypedOperationalReferences(dir, "development"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing order reference: %v", err)
	}

	write("inventory/stock_reservations.json", `[{"id":"res-1","tenant_id":"tenant-1","company_id":"company-2","reference_type":"sales_order","reference_id":"so-1"}]`)
	if err := validateTypedOperationalReferences(dir, "development"); err == nil || !strings.Contains(err.Error(), "another tenant or company") {
		t.Fatalf("cross-company order reference: %v", err)
	}
}

func TestValidateLoyaltyLedgerSaleReference(t *testing.T) {
	dir := t.TempDir()
	write := func(file, body string) {
		t.Helper()
		path := filepath.Join(dir, "development", file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("pos/sales.json", `[{"id":"sale-1","tenant_id":"tenant-1","company_id":"company-1"}]`)
	write("stub/loyalty/loyalty_ledgers.json", `[{"id":"ledger-1","tenant_id":"tenant-1","company_id":"company-1","reference_type":"SALE","reference_id":"sale-1"}]`)
	if err := validateTypedOperationalReferences(dir, "development"); err != nil {
		t.Fatalf("matching sale reference: %v", err)
	}
	write("stub/loyalty/loyalty_ledgers.json", `[{"id":"ledger-1","tenant_id":"tenant-1","company_id":"company-2","reference_type":"SALE","reference_id":"sale-1"}]`)
	if err := validateTypedOperationalReferences(dir, "development"); err == nil || !strings.Contains(err.Error(), "another tenant or company") {
		t.Fatalf("cross-company sale reference: %v", err)
	}
}

func TestValidateSalesDocumentCustomers(t *testing.T) {
	dir := t.TempDir()
	write := func(file, body string) {
		t.Helper()
		path := filepath.Join(dir, "development", file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("crm/customers.json", `[{"id":"customer-1","tenant_id":"tenant-1","company_id":"company-1","full_name":"Customer One"}]`)
	write("pos/sales_orders.json", `[{"id":"order-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","customer_name":"Customer One"}]`)
	write("procurement/quotations.json", `[{"id":"quote-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1","customer_name":"Customer One"}]`)
	if err := validateSalesDocumentCustomers(dir, "development"); err != nil {
		t.Fatalf("matching document customer: %v", err)
	}

	write("procurement/quotations.json", `[{"id":"quote-1","tenant_id":"tenant-1","company_id":"company-1","customer_id":"customer-1"}]`)
	if err := validateSalesDocumentCustomers(dir, "development"); err == nil || !strings.Contains(err.Error(), "customer_name is required") {
		t.Fatalf("missing quotation name: %v", err)
	}

	write("procurement/quotations.json", `[{"id":"quote-1","tenant_id":"tenant-1","company_id":"company-2","customer_id":"customer-1","customer_name":"Customer One"}]`)
	if err := validateSalesDocumentCustomers(dir, "development"); err == nil || !strings.Contains(err.Error(), "another tenant or company") {
		t.Fatalf("cross-company quotation customer: %v", err)
	}
}
