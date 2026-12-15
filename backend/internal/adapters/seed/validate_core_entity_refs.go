package seed

// validateCoreEntityRefs ensures warehouses, registers, products, product_variants, and sales
// reference valid tenants, companies, categories, brands, and vendors.
func validateCoreEntityRefs(seedDataDir, profile string) error {
	ids, err := loadCoreEntityIDSets(seedDataDir, profile)
	if err != nil {
		return err
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "hr/employees.json", "employees.json", func(i int, item map[string]any) error {
		return requireSeedRef("employees.json", i, item, "department_id", "departments.json", ids.departments)
	}); err != nil {
		return err
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "inventory/warehouses.json", "warehouses.json", func(i int, item map[string]any) error {
		if err := requireSeedRef("warehouses.json", i, item, "tenant_id", "tenants.json", ids.tenants); err != nil {
			return err
		}
		return requireSeedRef("warehouses.json", i, item, "company_id", "companies.json", ids.companies)
	}); err != nil {
		return err
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "pos/cashier_sessions.json", "cashier_sessions.json", func(i int, item map[string]any) error {
		if err := requireSeedRef("cashier_sessions.json", i, item, "cashier_id", "employees.json", ids.employees); err != nil {
			return err
		}
		return requireSeedRef("cashier_sessions.json", i, item, "register_id", "registers.json", ids.registers)
	}); err != nil {
		return err
	}

	const terminalConfigs = "pos/pos_terminal_configs.json"
	if err := forEachMergedSeedItems(seedDataDir, profile, terminalConfigs, terminalConfigs, func(i int, item map[string]any) error {
		if err := requireSeedField(terminalConfigs, i, item, "register_id"); err != nil {
			return err
		}
		if err := requireSeedRef(terminalConfigs, i, item, "register_id", "registers.json", ids.registers); err != nil {
			return err
		}
		if err := requireSeedRef(terminalConfigs, i, item, "company_id", "companies.json", ids.companies); err != nil {
			return err
		}
		if err := requireSeedRef(terminalConfigs, i, item, "tenant_id", "tenants.json", ids.tenants); err != nil {
			return err
		}
		return requireSeedRef(terminalConfigs, i, item, "employee_id", "employees.json", ids.employees)
	}); err != nil {
		return err
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "pos/registers.json", "registers.json", func(i int, item map[string]any) error {
		if err := requireSeedRef("registers.json", i, item, "tenant_id", "tenants.json", ids.tenants); err != nil {
			return err
		}
		return requireSeedRef("registers.json", i, item, "company_id", "companies.json", ids.companies)
	}); err != nil {
		return err
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "catalog/products.json", "products.json", func(i int, item map[string]any) error {
		if err := requireSeedRef("products.json", i, item, "tenant_id", "tenants.json", ids.tenants); err != nil {
			return err
		}
		if err := requireSeedRef("products.json", i, item, "company_id", "companies.json", ids.companies); err != nil {
			return err
		}
		if err := requireSeedRef("products.json", i, item, "category_id", "categories.json", ids.categories); err != nil {
			return err
		}
		if err := requireSeedRef("products.json", i, item, "brand_id", "brands.json", ids.brands); err != nil {
			return err
		}
		return requireSeedRef("products.json", i, item, "supplier_id", "vendors.json", ids.suppliers)
	}); err != nil {
		return err
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "catalog/product_variants.json", "product_variants.json", func(i int, item map[string]any) error {
		return requireSeedRef("product_variants.json", i, item, "product_id", "products.json", ids.products)
	}); err != nil {
		return err
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "pos/sales.json", "sales.json", func(i int, item map[string]any) error {
		if err := requireSeedRef("sales.json", i, item, "tenant_id", "tenants.json", ids.tenants); err != nil {
			return err
		}
		if err := requireSeedRef("sales.json", i, item, "company_id", "companies.json", ids.companies); err != nil {
			return err
		}
		if err := requireSeedRef("sales.json", i, item, "register_id", "registers.json", ids.registers); err != nil {
			return err
		}
		if err := requireSeedRef("sales.json", i, item, "session_id", "cashier_sessions.json", ids.sessions); err != nil {
			return err
		}
		if err := requireSeedRef("sales.json", i, item, "customer_id", "customers.json", ids.customers); err != nil {
			return err
		}
		return requireSeedRef("sales.json", i, item, "cashier_id", "employees.json", ids.employees)
	}); err != nil {
		return err
	}

	for _, pair := range []struct{ file, field string }{
		{"pos/cash_movements.json", "cashier_id"},
		{"pos/returns.json", "cashier_id"},
		{"finance/transaction_ledgers.json", "cashier_id"},
		{"pos/cashier_ledgers.json", "cashier_id"},
	} {
		if err := forEachMergedSeedItems(seedDataDir, profile, pair.file, pair.file, func(i int, item map[string]any) error {
			return requireSeedRef(pair.file, i, item, pair.field, "employees.json", ids.employees)
		}); err != nil {
			return err
		}
	}

	if err := forEachMergedSeedItems(seedDataDir, profile, "pos/cashier_ledgers.json", "cashier_ledgers.json", func(i int, item map[string]any) error {
		if err := requireSeedRef("cashier_ledgers.json", i, item, "session_id", "cashier_sessions.json", ids.sessions); err != nil {
			return err
		}
		return requireSeedRef("cashier_ledgers.json", i, item, "register_id", "registers.json", ids.registers)
	}); err != nil {
		return err
	}

	return forEachMergedSeedItems(seedDataDir, profile, "pos/cash_movements.json", "cash_movements.json", func(i int, item map[string]any) error {
		return requireSeedRef("cash_movements.json", i, item, "register_id", "registers.json", ids.registers)
	})
}
