package seed

import (
	"errors"
	"fmt"
	"os"
)

type companySeedRef struct {
	childFile  string
	field      string
	parentFile string
}

var companySeedRefs = []companySeedRef{
	{"catalog/products.json", "category_id", "catalog/categories.json"},
	{"catalog/products.json", "brand_id", "catalog/brands.json"},
	{"catalog/products.json", "supplier_id", "inventory/vendors.json"},
	{"catalog/product_variants.json", "product_id", "catalog/products.json"},
	{"inventory/purchase_orders.json", "supplier_id", "inventory/vendors.json"},
	{"inventory/purchase_order_items.json", "purchase_order_id", "inventory/purchase_orders.json"},
	{"inventory/purchase_order_items.json", "product_id", "catalog/products.json"},
	{"inventory/purchase_order_items.json", "product_variant_id", "catalog/product_variants.json"},
	{"inventory/goods_receipts.json", "supplier_id", "inventory/vendors.json"},
	{"inventory/stock_levels.json", "product_id", "catalog/products.json"},
	{"inventory/stock_levels.json", "product_variant_id", "catalog/product_variants.json"},
	{"inventory/stock_levels.json", "warehouse_id", "inventory/warehouses.json"},
	{"inventory/stock_transfers.json", "from_warehouse_id", "inventory/warehouses.json"},
	{"inventory/stock_transfers.json", "to_warehouse_id", "inventory/warehouses.json"},
	{"pos/cashier_sessions.json", "cashier_id", "hr/employees.json"},
	{"pos/cashier_sessions.json", "register_id", "pos/registers.json"},
	{"pos/sales.json", "cashier_id", "hr/employees.json"},
	{"pos/sales.json", "register_id", "pos/registers.json"},
	{"pos/sales.json", "session_id", "pos/cashier_sessions.json"},
	{"pos/sale_items.json", "sale_id", "pos/sales.json"},
	{"pos/sale_items.json", "product_id", "catalog/products.json"},
	{"pos/sale_items.json", "product_variant_id", "catalog/product_variants.json"},
	{"pos/cash_movements.json", "cashier_id", "hr/employees.json"},
	{"pos/cashier_ledgers.json", "cashier_id", "hr/employees.json"},
	{"crm/gift_cards.json", "customer_id", "crm/customers.json"},
}

func validateCompanySeedRefs(seedDataDir, profile string) error {
	cache := make(map[string][]map[string]any)
	missing := make(map[string]bool)
	load := func(file string) ([]map[string]any, error) {
		if rows, ok := cache[file]; ok {
			return rows, nil
		}
		if missing[file] {
			return nil, nil
		}
		rows, err := LoadMergedJSON(seedDataDir, profile, file)
		if errors.Is(err, os.ErrNotExist) {
			missing[file] = true
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		cache[file] = rows
		return rows, nil
	}
	for _, ref := range companySeedRefs {
		children, err := load(ref.childFile)
		if err != nil || len(children) == 0 {
			if err != nil {
				return err
			}
			continue
		}
		parents, err := load(ref.parentFile)
		if err != nil {
			return err
		}
		byID := make(map[string]map[string]any, len(parents))
		for _, parent := range parents {
			byID[strVal(parent["id"])] = parent
		}
		for _, child := range children {
			parentID := strVal(child[ref.field])
			if parentID == "" {
				continue
			}
			parent, ok := byID[parentID]
			if !ok {
				return fmt.Errorf("%s: %s %q references missing %s %q", ref.childFile, ref.field, strVal(child["id"]), ref.parentFile, parentID)
			}
			if strVal(child["tenant_id"]) != strVal(parent["tenant_id"]) ||
				strVal(child["company_id"]) != strVal(parent["company_id"]) {
				return fmt.Errorf("%s: %s %q has different tenant/company from %s %q", ref.childFile, ref.field, strVal(child["id"]), ref.parentFile, parentID)
			}
		}
	}
	return nil
}
