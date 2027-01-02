package seed

import (
	"fmt"
	"os"
	"strings"
)

// junkCategoryNames rejects workflow/test placeholder categories that must not
// ship in curated seed bundles.
var junkCategoryNames = map[string]struct{}{
	"package added": {},
	"صف جديد":       {},
	"تم التعديل":    {},
	"محتاج تعديل":   {},
	"delete me":     {},
}

func validateCatalogAndStaffQuality(seedDataDir, profile string) error {
	if err := validateCategoryQuality(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateProductQuality(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateVariantQuality(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateAttributeQuality(seedDataDir, profile); err != nil {
		return err
	}
	if !isDemoSeedProfile(profile) {
		if err := validateProductionEmployeeQuality(seedDataDir, profile); err != nil {
			return err
		}
	}
	return nil
}

func validateCategoryQuality(seedDataDir, profile string) error {
	items, err := LoadMergedJSON(seedDataDir, profile, "catalog/categories.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("catalog/categories.json: %w", err)
	}
	for i, item := range items {
		rawName, _ := item["name"].(string)
		trimmed := strings.TrimSpace(rawName)
		if rawName != trimmed {
			return fmt.Errorf("catalog/categories.json: item %q (index %d): name %q has leading or trailing whitespace", strVal(item["id"]), i, rawName)
		}
		if _, bad := junkCategoryNames[strings.ToLower(trimmed)]; bad {
			return fmt.Errorf("catalog/categories.json: item %q (index %d): placeholder category name %q is not allowed", strVal(item["id"]), i, trimmed)
		}
	}
	return nil
}

func validateProductQuality(seedDataDir, profile string) error {
	items, err := LoadMergedJSON(seedDataDir, profile, "catalog/products.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("catalog/products.json: %w", err)
	}
	for i, item := range items {
		if strVal(item["deleted_at"]) != "" {
			continue
		}
		id := strVal(item["id"])
		name := strVal(item["name"])
		lower := strings.ToLower(name)
		if strings.Contains(lower, "(copy)") || strings.Contains(lower, "delete me") || lower == "tetrt123" {
			return fmt.Errorf("catalog/products.json: item %q (index %d): duplicate/test product name %q is not allowed", id, i, name)
		}
		catID := strVal(item["category_id"])
		if catID == "" {
			continue
		}
		if rawIDs, ok := item["category_ids"].([]any); ok && len(rawIDs) > 0 {
			found := false
			for _, v := range rawIDs {
				if strVal(v) == catID {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("catalog/products.json: item %q (index %d): category_id %q missing from category_ids", id, i, catID)
			}
		}
	}
	return nil
}

func validateVariantQuality(seedDataDir, profile string) error {
	items, err := LoadMergedJSON(seedDataDir, profile, "catalog/product_variants.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("catalog/product_variants.json: %w", err)
	}
	seenSKU := make(map[string]int, len(items))
	for i, item := range items {
		if strVal(item["deleted_at"]) != "" {
			continue
		}
		id := strVal(item["id"])
		sku := strings.TrimSpace(strVal(item["sku"]))
		if sku == "" {
			return fmt.Errorf("catalog/product_variants.json: item %q (index %d): variant sku is required", id, i)
		}
		coKey := strVal(item["company_id"]) + "|" + strings.ToLower(sku)
		if err := rememberUniqueSeedValue("catalog/product_variants.json", "company sku", coKey, i, seenSKU); err != nil {
			return err
		}
		if price, ok := toFloat(item["price"]); !ok || price <= 0 {
			return fmt.Errorf("catalog/product_variants.json: item %q (index %d): variant price must be > 0 (got %v)", id, i, item["price"])
		}
	}
	return nil
}

func validateAttributeQuality(seedDataDir, profile string) error {
	items, err := LoadMergedJSON(seedDataDir, profile, "catalog/product_attributes.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("catalog/product_attributes.json: %w", err)
	}
	for i, item := range items {
		id := strVal(item["id"])
		code := strings.TrimSpace(strVal(item["attribute_code"]))
		if code != "" && strings.Trim(code, "_") == "" {
			return fmt.Errorf("catalog/product_attributes.json: item %q (index %d): attribute_code %q cannot be underscores only", id, i, code)
		}
		if strings.TrimSpace(strVal(item["attribute_name"])) == "" && strings.TrimSpace(strVal(item["name"])) == "" {
			return fmt.Errorf("catalog/product_attributes.json: item %q (index %d): attribute_name or name is required", id, i)
		}
	}
	return nil
}

func validateProductionEmployeeQuality(seedDataDir, profile string) error {
	items, err := LoadMergedJSON(seedDataDir, profile, "hr/employees.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("hr/employees.json: %w", err)
	}
	for i, item := range items {
		id := strVal(item["id"])
		email := strings.ToLower(strings.TrimSpace(strVal(item["email"])))
		if strings.HasPrefix(email, "test.") || strings.HasPrefix(email, "demo.") {
			return fmt.Errorf("hr/employees.json: item %q (index %d): dev/test employee %q must not exist in production seed", id, i, email)
		}
		if strings.EqualFold(strings.TrimSpace(strVal(item["last_name"])), "Employee") {
			return fmt.Errorf("hr/employees.json: item %q (index %d): placeholder last_name %q is not allowed in production seed", id, i, item["last_name"])
		}
	}
	return nil
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
