package repository

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entityregistry"
)

// entityKey normalizes an entity name to the same key used by resolveTable for entity_table lookup.
func entityKey(entity string) string {
	key := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(entity), "_", ""))
	return strings.ReplaceAll(key, "-", "")
}

// canonicalCSVEntityNames are distinct entity names the registry must keep.
// Automation and AutomationTemplate were removed — tables dropped in migration 000136.
var canonicalCSVEntityNames = []string{
	"AuditLog",
	"Brand", "CashMovement", "CashTransactionReason", "CashierLedger", "CashierSession",
	"Category", "Account", "Company", "Currency", "Customer", "CustomerTransaction",
	"Deal", "Department", "Document", "DocumentVersion",
	"Employee", "GiftCard", "GoodsReceipt", "IdempotencyRecord", "ImportHistory",
	"Invoice", "JournalEntry", "LoyaltyLedger", "Module", "Notification",
	"POSTerminalConfig", "Package", "Payment", "PriceHistory",
	"Product", "ProductAttribute", "ProductVariant",
	"Promotion", "Receipt", "ReceiptTemplate",
	"Register", "Return", "Role", "RoleTemplate", "Sale", "SalesOrder",
	"StockAdjustment", "StockLevel", "StockMovement", "SubscriptionPlan", "Vendor",
	"SystemSetting", "Task", "TaskTemplate", "TaxRule", "Template", "Tenant",
	"TenantModule", "TimeLog", "TransactionLedger", "UnitOfMeasure",
	"UserRole", "UserSession", "Warehouse",
}

func TestEntityTableHasAllCanonicalCSVEntities(t *testing.T) {
	for _, name := range canonicalCSVEntityNames {
		key := entityKey(name)
		if _, ok := entityregistry.GetTableName(key); !ok {
			t.Errorf(
				"entity registry missing mapping for entity %q (key %q)",
				name,
				key,
			)
		}
	}
}
