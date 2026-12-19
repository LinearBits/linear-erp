package finance

import (
	"slices"
	"testing"
)

func TestManifestRequiredFieldsMatchPersistenceColumns(t *testing.T) {
	want := map[string][]string{
		"journalentry": {"journal_number"},
		"account":      {"account_code", "account_name"},
		"payment":      {"amount"},
		"budget":       {"name", "fiscal_year"},
		"fixedasset":   {"asset_code", "name", "category"},
		"currency":     {"code", "name"},
		"expense":      {"amount", "category"},
		"invoice":      {"invoice_number", "total", "customer_id"},
	}
	for _, entity := range financeManifest.Entities {
		if fields, ok := want[entity.Name]; ok && !slices.Equal(entity.RequiredFields, fields) {
			t.Fatalf("%s required fields = %v, want %v", entity.Name, entity.RequiredFields, fields)
		}
	}
}

func TestAccountActivationIsTheActiveFlag(t *testing.T) {
	for _, entity := range financeManifest.Entities {
		if entity.Name != "account" {
			continue
		}
		if len(entity.AllowedStatuses) != 0 || len(entity.Transitions) != 0 {
			t.Fatalf("account activation is is_active, got statuses %v transitions %v", entity.AllowedStatuses, entity.Transitions)
		}
		return
	}
	t.Fatal("account entity missing from the finance manifest")
}

func TestManifestStatusesMatchDatabaseConstraints(t *testing.T) {
	want := map[string][]string{
		"journalentry": {"draft", "pending", "posted", "voided", "reversed", "cancelled"},
		"payment":      {"pending", "completed", "failed", "refunded", "cancelled", "voided"},
		"expense":      {"draft", "pending", "approved", "rejected", "paid", "cancelled"},
		"budget":       {"draft", "pending", "approved", "closed"}, // budgets_status_check (000223)
		"fixedasset":   {"draft", "pending", "active", "disposed"},
	}
	for _, entity := range financeManifest.Entities {
		if statuses, ok := want[entity.Name]; ok && !slices.Equal(entity.AllowedStatuses, statuses) {
			t.Fatalf("%s statuses = %v, want %v", entity.Name, entity.AllowedStatuses, statuses)
		}
	}
}

// The shop Payments list asks for money in (direction "in") only.
func TestPaymentListAllowsFilteringByDirection(t *testing.T) {
	for _, entity := range financeManifest.Entities {
		if entity.Name != "payment" {
			continue
		}
		if !slices.Contains(entity.AllowedFilterFields, "direction") {
			t.Fatalf("payment filters %v missing direction", entity.AllowedFilterFields)
		}
		return
	}
	t.Fatal("payment entity missing from the finance manifest")
}

// Cost centre spend and the close checklist read the expenses dated in a
// period, however many newer ones there are.
func TestExpenseListAllowsFilteringByExpenseDate(t *testing.T) {
	for _, entity := range financeManifest.Entities {
		if entity.Name != "expense" {
			continue
		}
		if !slices.Contains(entity.AllowedFilterFields, "expense_date") {
			t.Fatalf("expense filters %v missing expense_date", entity.AllowedFilterFields)
		}
		if !slices.Contains(entity.AllowedSortFields, "expense_date") {
			t.Fatalf("expense sort fields %v missing expense_date", entity.AllowedSortFields)
		}
		return
	}
	t.Fatal("expense entity missing from the finance manifest")
}

// Account pickers ("Paid from" a cash or bank account) list accounts of one
// type or subtype.
func TestAccountListAllowsFilteringByTypeAndSubtype(t *testing.T) {
	for _, entity := range financeManifest.Entities {
		if entity.Name != "account" {
			continue
		}
		for _, field := range []string{"account_type", "account_subtype", "is_active"} {
			if !slices.Contains(entity.AllowedFilterFields, field) {
				t.Fatalf("account filters %v missing %s", entity.AllowedFilterFields, field)
			}
		}
		return
	}
	t.Fatal("account entity missing from the finance manifest")
}

// Duplicate purchase-bill checks filter invoices by supplier_id and supplier_invoice_ref.
func TestInvoiceListAllowsFilteringBySupplierInvoiceRef(t *testing.T) {
	for _, entity := range financeManifest.Entities {
		if entity.Name != "invoice" {
			continue
		}
		for _, field := range []string{"invoice_type", "supplier_id", "supplier_invoice_ref"} {
			if !slices.Contains(entity.AllowedFilterFields, field) {
				t.Fatalf("invoice filters %v missing %s", entity.AllowedFilterFields, field)
			}
		}
		return
	}
	t.Fatal("invoice entity missing from the finance manifest")
}
