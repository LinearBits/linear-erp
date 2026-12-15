package seed

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func decodeSeedRecords(name string, data []byte) ([]map[string]any, error) {
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("%s: invalid JSON: %w", name, err)
	}
	return items, nil
}

func requireSeedRecordFields(name string, index int, item map[string]any, fields ...string) error {
	id := strVal(item["id"])
	for _, field := range fields {
		if strVal(item[field]) != "" {
			continue
		}
		if field == "id" || id == "" {
			return fmt.Errorf("%s: item at index %d: required field %q is missing or empty", name, index, field)
		}
		return fmt.Errorf("%s: item %q (index %d): required field %q is missing or empty", name, id, index, field)
	}
	return nil
}

func validateSeedRecords(name string, data []byte, fields ...string) error {
	items, err := decodeSeedRecords(name, data)
	if err != nil {
		return err
	}
	for i, item := range items {
		if err := requireSeedRecordFields(name, i, item, fields...); err != nil {
			return err
		}
	}
	return nil
}

func rememberUniqueSeedValue(name, label, value string, index int, seen map[string]int) error {
	if value == "" {
		return nil
	}
	if prev, ok := seen[value]; ok {
		return fmt.Errorf("%s: duplicate %s %q at index %d (first at %d)", name, label, value, index, prev)
	}
	seen[value] = index
	return nil
}

// warnIncompleteEmployeePOSIdentity flags a POS employee without a badge or
// barcode. A PIN is never in the seed files: the seed sets one from
// SEED_DEV_EMPLOYEE_PIN (or the development default), else the employee sets it.
func warnIncompleteEmployeePOSIdentity(file, employeeID, fullName, posRole, badgeID, barcode string) {
	if posRole == "" {
		return
	}
	wctx := logging.WithOperation(logging.RootContext("seed", "validate"), "seed", "employees_schema")
	for _, missing := range []struct {
		value string
		event string
	}{
		{badgeID, "seed.validate.employee_missing_badge_id"},
		{barcode, "seed.validate.employee_missing_barcode"},
	} {
		if missing.value != "" {
			continue
		}
		logging.InfraEvent(
			wctx, slog.LevelWarn, missing.event,
			slog.String("file", file),
			slog.String("employee_id", employeeID),
			slog.String("full_name", fullName),
			slog.String("pos_role", posRole),
		)
	}
}

func validateModulesSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "code", "name")
}

func validateTenantsSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "name")
}

func validateCompaniesSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "tenant_id", "name")
}

func validateWarehousesSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "name", "code")
}

func validateRegistersSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "name", "code", "tenant_id", "company_id")
}

func validateCategoriesSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "name", "code")
}

func validateBrandsSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "name")
}

func validateRolesSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "name")
}

func validateTenantModulesSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "module_id")
}

func validateProductsSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "name")
}

func validateProductVariantsSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "product_id")
}

func validateSalesSchema(name string, data []byte) error {
	return validateSeedRecords(name, data, "id", "tenant_id", "company_id", "register_id")
}

func validateEmployeesSchema(name string, data []byte) error {
	items, err := decodeSeedRecords(name, data)
	if err != nil {
		return err
	}
	seenBadge := make(map[string]int)
	seenBarcode := make(map[string]int)
	seenEmpNum := make(map[string]int)
	for i, item := range items {
		if err := requireSeedRecordFields(name, i, item, "id"); err != nil {
			return err
		}
		id := strVal(item["id"])
		if strVal(item["full_name"]) == "" && strVal(item["first_name"]) == "" {
			return fmt.Errorf(
				"%s: item %q (index %d): at least one of full_name or first_name is required",
				name,
				id,
				i,
			)
		}
		if err := requireSeedRecordFields(name, i, item, "tenant_id", "company_id"); err != nil {
			return err
		}

		posRole := strVal(item["pos_role"])
		badgeID := strVal(item["badge_id"])
		barcode := strVal(item["barcode"])
		empNum := strVal(item["employee_number"])
		warnIncompleteEmployeePOSIdentity(name, id, strVal(item["full_name"]), posRole, badgeID, barcode)

		if err := rememberUniqueSeedValue(name, "badge_id", badgeID, i, seenBadge); err != nil {
			return err
		}
		if err := rememberUniqueSeedValue(name, "barcode", barcode, i, seenBarcode); err != nil {
			return err
		}
		if err := rememberUniqueSeedValue(name, "employee_number", empNum, i, seenEmpNum); err != nil {
			return err
		}
	}
	return nil
}
