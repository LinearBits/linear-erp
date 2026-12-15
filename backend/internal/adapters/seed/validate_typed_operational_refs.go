package seed

import (
	"fmt"
	"strings"
)

type typedSeedScope struct {
	tenantID  string
	companyID string
}

func validateTypedOperationalReferences(seedDataDir, profile string) error {
	specs := []struct {
		file         string
		typeField    string
		idField      string
		parentByType map[string]string
	}{
		{"pos/cash_movements.json", "reference_type", "reference_id", map[string]string{"return": "pos/returns.json"}},
		{"pos/customer_transactions.json", "reference_type", "reference_id", map[string]string{
			"payment": "pos/payments.json", "return": "pos/returns.json", "sale": "pos/sales.json", "sale_change": "pos/sales.json",
		}},
		{"inventory/stock_movements.json", "reference_type", "reference_id", map[string]string{"sale": "pos/sales.json"}},
		{"stub/loyalty/loyalty_ledgers.json", "reference_type", "reference_id", map[string]string{"SALE": "pos/sales.json"}},
		{"inventory/stock_reservations.json", "reference_type", "reference_id", map[string]string{
			"sales_order": "pos/sales_orders.json", "transfer": "inventory/stock_transfers.json",
		}},
		{"crm/customer_interactions.json", "entity_type", "entity_id", map[string]string{"customer": "crm/customers.json"}},
	}
	parents := make(map[string]map[string]typedSeedScope)
	for _, spec := range specs {
		for _, parentFile := range spec.parentByType {
			if _, loaded := parents[parentFile]; loaded {
				continue
			}
			parents[parentFile] = make(map[string]typedSeedScope)
			if err := forEachMergedSeedItems(seedDataDir, profile, parentFile, parentFile, func(_ int, item map[string]any) error {
				id := strVal(item["id"])
				if id != "" {
					parents[parentFile][id] = typedSeedScope{strVal(item["tenant_id"]), strVal(item["company_id"])}
				}
				return nil
			}); err != nil {
				return err
			}
		}
		if err := forEachMergedSeedItems(seedDataDir, profile, spec.file, spec.file, func(index int, item map[string]any) error {
			refType := strVal(item[spec.typeField])
			parentFile, known := spec.parentByType[refType]
			if !known {
				return nil
			}
			refID := strVal(item[spec.idField])
			parent, found := parents[parentFile][refID]
			if refID == "" || !found {
				return fmt.Errorf("%s: item at index %d (id=%s): %s %q (%s) not found in %s", spec.file, index, strVal(item["id"]), spec.idField, refID, refType, parentFile)
			}
			if parent.tenantID != strVal(item["tenant_id"]) || parent.companyID != strVal(item["company_id"]) {
				return fmt.Errorf("%s: item at index %d (id=%s): %s %q (%s) belongs to another tenant or company", spec.file, index, strVal(item["id"]), spec.idField, refID, refType)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func validateSalesDocumentCustomers(seedDataDir, profile string) error {
	const customerFile = "crm/customers.json"
	customers := make(map[string]typedSeedScope)
	if err := forEachMergedSeedItems(seedDataDir, profile, customerFile, customerFile, func(_ int, item map[string]any) error {
		if id := strVal(item["id"]); id != "" {
			customers[id] = typedSeedScope{strVal(item["tenant_id"]), strVal(item["company_id"])}
		}
		return nil
	}); err != nil {
		return err
	}
	for _, file := range []string{"pos/sales_orders.json", "procurement/quotations.json"} {
		if err := forEachMergedSeedItems(seedDataDir, profile, file, file, func(index int, item map[string]any) error {
			customerID := strings.TrimSpace(strVal(item["customer_id"]))
			customer, found := customers[customerID]
			if customerID == "" || !found {
				return fmt.Errorf("%s: item at index %d (id=%s): customer_id %q not found in %s", file, index, strVal(item["id"]), customerID, customerFile)
			}
			if customer.tenantID != strVal(item["tenant_id"]) || customer.companyID != strVal(item["company_id"]) {
				return fmt.Errorf("%s: item at index %d (id=%s): customer_id %q belongs to another tenant or company", file, index, strVal(item["id"]), customerID)
			}
			if strings.TrimSpace(strVal(item["customer_name"])) == "" {
				return fmt.Errorf("%s: item at index %d (id=%s): customer_name is required", file, index, strVal(item["id"]))
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
