package seed

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

type coreEntityIDSets struct {
	tenants     map[string]bool
	companies   map[string]bool
	categories  map[string]bool
	brands      map[string]bool
	suppliers   map[string]bool
	products    map[string]bool
	registers   map[string]bool
	sessions    map[string]bool
	customers   map[string]bool
	employees   map[string]bool
	departments map[string]bool
}

func loadCoreEntityIDSets(seedDataDir, profile string) (coreEntityIDSets, error) {
	var ids coreEntityIDSets
	var err error
	if ids.tenants, err = loadIDSetMerged(seedDataDir, profile, "tenant/tenants.json"); err != nil {
		return ids, err
	}
	if ids.companies, err = loadIDSetMerged(seedDataDir, profile, "tenant/companies.json"); err != nil {
		return ids, err
	}
	if ids.categories, err = loadIDSetMerged(seedDataDir, profile, "catalog/categories.json"); err != nil {
		return ids, err
	}
	if ids.brands, err = loadIDSetMerged(seedDataDir, profile, "catalog/brands.json"); err != nil {
		return ids, err
	}
	if ids.suppliers, err = loadIDSetMerged(seedDataDir, profile, "inventory/vendors.json"); err != nil {
		return ids, err
	}
	if ids.products, err = loadIDSetMerged(seedDataDir, profile, "catalog/products.json"); err != nil {
		return ids, err
	}
	if ids.registers, err = loadIDSetMerged(seedDataDir, profile, "pos/registers.json"); err != nil {
		return ids, err
	}
	if ids.sessions, err = loadIDSetMerged(seedDataDir, profile, "pos/cashier_sessions.json"); err != nil {
		return ids, err
	}
	if ids.customers, err = loadIDSetMerged(seedDataDir, profile, "crm/customers.json"); err != nil {
		return ids, err
	}
	if ids.employees, err = loadIDSetMerged(seedDataDir, profile, "hr/employees.json"); err != nil {
		return ids, err
	}
	if ids.departments, err = loadIDSetMerged(seedDataDir, profile, "hr/departments.json"); err != nil {
		return ids, err
	}
	return ids, nil
}

func forEachMergedSeedItems(
	seedDataDir, profile, relPath, errLabel string,
	fn func(i int, item map[string]any) error,
) error {
	data, err := readMergedFile(seedDataDir, profile, relPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("%s: read: %w", errLabel, err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("%s: invalid JSON: %w", errLabel, err)
	}
	for i, item := range items {
		if err := fn(i, item); err != nil {
			return err
		}
	}
	return nil
}

func requireSeedRef(label string, i int, item map[string]any, field, catalog string, ids map[string]bool) error {
	v := strVal(item[field])
	if v != "" && ids != nil && !ids[v] {
		return fmt.Errorf(
			"%s: item at index %d (id=%s): %s %q not found in %s",
			label,
			i,
			strVal(item["id"]),
			field,
			v,
			catalog,
		)
	}
	return nil
}

func requireSeedField(label string, i int, item map[string]any, field string) error {
	if strVal(item[field]) == "" {
		return fmt.Errorf("%s: item at index %d (id=%s): %s is required", label, i, strVal(item["id"]), field)
	}
	return nil
}
