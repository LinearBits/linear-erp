package quality

import (
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"

	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Filter-only aliases documented in repository normalization (not real columns).
var schemaFilterFieldAliases = map[string]map[string]string{
	"warehouses": {
		"warehouse_id": "id",
	},
	"batches": {
		"quantity_available": "quantity",
	},
	"landed_costs": {
		"calculation_date":  "created_at",
		"purchase_order_id": "goods_receipt_id",
		"product_id":        "goods_receipt_id", // legacy UI key; receipt is the stored FK
	},
	"quality_inspections": {
		"inspection_date": "inspected_at",
	},
	"stock_reservations": {
		"transaction_id": "reference_id",
	},
	"serial_numbers": {
		"received_date": "created_at",
	},
	"work_orders": {
		"start_date": "planned_start",
	},
	"system_settings": {
		"key": "setting_key",
	},
	"tasks": {
		"due_date": "due_at",
	},
	"cashier_sessions": {
		"timestamp": "opened_at",
	},
	"cash_movements": {
		"timestamp":        "created_at",
		"transaction_date": "created_at",
	},
	"receipts": {
		"sale_date": "issued_at",
	},
	"purchase_orders": {
		"order_date":     "created_at",
		"receipt_date":   "created_at",
		"po_type":        "status",
		"requisition_id": "order_number",
	},
	"sales_orders": {
		"invoice_date": "order_date",
		"quotation_id": "id",
	},
	"quotations": {
		"quote_date": "created_at",
	},
	"price_lists": {
		"priority": "created_at",
	},
	"leave_balances": {
		"employee_name": "employee_id",
	},
	"time_logs": {
		"user_id": "employee_id",
	},
	"user_preferences": {
		"pref_key": "theme_preferences",
	},
	"sys_admin_configs": {
		"scope": "category",
	},
	"work_centers": {
		"is_active": "status",
	},
	"documents": {
		"employee_id": "entity_id",
	},
	"comments": {
		"document_id": "entity_id",
	},
	"reservations": {
		"resource_id": "table_layout_id",
	},
}

// virtualListFields are query-engine keys that are not physical columns.
var virtualListFields = map[string]bool{
	"overlaps_start": true,
	"overlaps_end":   true,
}

func loadAllSchemaColumnsForTest(t *testing.T) map[string]map[string]bool {
	t.Helper()
	return schemasql.Columns(t)
}

func schemaHasColumn(tableCols map[string]map[string]bool, table, field string) bool {
	if virtualListFields[field] {
		return true
	}
	field = strings.TrimSpace(field)
	if aliasTable, ok := schemaFilterFieldAliases[table]; ok {
		if canonical, ok := aliasTable[field]; ok {
			field = canonical
		}
	}
	cols := tableCols[table]
	return cols != nil && cols[field]
}

func TestPluginListPolicyFields_matchSchema(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}

	schemaCols := loadAllSchemaColumnsForTest(t)
	var missing []string

	for _, m := range pluginkit.All() {
		for _, e := range m.Entities {
			table := strings.TrimSpace(e.Table)
			if table == "" {
				continue
			}
			if schemaCols[table] == nil {
				continue
			}
			for _, field := range e.AllowedSortFields {
				if !schemaHasColumn(schemaCols, table, field) {
					missing = append(missing, m.ID+":"+e.Name+" sort field "+field+" missing on "+table)
				}
			}
			for _, field := range e.AllowedFilterFields {
				if !schemaHasColumn(schemaCols, table, field) {
					missing = append(missing, m.ID+":"+e.Name+" filter field "+field+" missing on "+table)
				}
			}
		}
	}

	if len(missing) > 0 {
		t.Fatalf("plugin list policy fields without backing schema columns:\n%s", strings.Join(missing, "\n"))
	}
}

// The memberships page asks for the active members that end soon, soonest first.
func TestMembersListByTheirEnd(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	if err := entitypolicy.ValidateFilterFields("Member", map[string]any{"status": "active", "expires_at": map[string]any{"$lt": "2026-12-01"}}); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"expires_at", "created_at"} {
		if !entitypolicy.IsAllowedSortField("Member", field) {
			t.Fatalf("members cannot be sorted by %s", field)
		}
	}
}

// The loyalty hub ranks every active account by its balance.
func TestLoyaltyAccountsSortByPoints(t *testing.T) {
	if err := app.BootstrapPluginsForTest(); err != nil {
		t.Fatalf("bootstrap plugins: %v", err)
	}
	if !entitypolicy.IsAllowedSortField("LoyaltyAccount", "total_points") {
		t.Fatal("loyalty accounts cannot be sorted by total_points")
	}
}
