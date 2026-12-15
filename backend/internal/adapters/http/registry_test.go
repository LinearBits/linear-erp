package http

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
)

func TestEntitySupportRegistry_CoreEntitiesImplemented(t *testing.T) {
	coreEntities := []string{
		"Product", "Customer", "Sale", "Invoice", "Payment",
		"StockLevel", "StockMovement", "Employee", "PurchaseOrder",
		"Category", "Vendor",
		"Warehouse", "Register", "Notification", "AuditLog",
		"Return", "SalesOrder", "SystemSetting", "TaxRule",
		"Promotion", "GiftCard", "Quotation",
		"JournalEntry", "Account", "Expense", "Budget",
		"ProductVariant", "CashierSession", "TimeLog",
	}

	for _, entity := range coreEntities {
		t.Run(entity, func(t *testing.T) {
			state := entitypolicy.EntitySupportStateInternal(entity)
			if state != entitypolicy.SupportImplemented {
				t.Errorf("entity %q: expected %s, got %s", entity, entitypolicy.SupportImplemented, state)
			}
		})
	}
}

func TestEntitySupportRegistry_UnknownEntityReturnsPlanned(t *testing.T) {
	state := entitypolicy.EntitySupportStateInternal("CompletelyFakeEntity123")
	if state != entitypolicy.SupportPlanned {
		t.Errorf("expected %s for unknown entity, got %s", entitypolicy.SupportPlanned, state)
	}
}
