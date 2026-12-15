package seed

import (
	"errors"
	"fmt"
	"os"
)

func validateFinanceTypedReferences(seedDataDir, profile string) error {
	targets := map[string]string{
		"sale":        "pos/sales.json",
		"return":      "pos/returns.json",
		"payroll_run": "hr/payroll_runs.json",
		"payment":     "pos/payments.json",
		"journal":     "finance/journals.json",
	}
	byType := make(map[string]map[string]map[string]any, len(targets))
	for kind, file := range targets {
		items, err := LoadMergedJSON(seedDataDir, profile, file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s: %w", file, err)
		}
		byID := make(map[string]map[string]any, len(items))
		for _, item := range items {
			byID[strVal(item["id"])] = item
		}
		byType[kind] = byID
	}
	for _, source := range []struct{ file string }{
		{"finance/journals.json"},
		{"finance/transaction_ledgers.json"},
		{"pos/payments.json"},
	} {
		if err := forEachMergedSeedItems(seedDataDir, profile, source.file, source.file, func(index int, item map[string]any) error {
			kind := strVal(item["reference_type"])
			referenceID := strVal(item["reference_id"])
			if referenceID == "" {
				return nil
			}
			byID, known := byType[kind]
			if !known {
				return nil
			}
			target, found := byID[referenceID]
			if !found {
				return fmt.Errorf("%s: item at index %d (id=%s): %s reference_id %q not found in %s", source.file, index, strVal(item["id"]), kind, referenceID, targets[kind])
			}
			for _, field := range []string{"tenant_id", "company_id"} {
				if strVal(item[field]) != strVal(target[field]) {
					return fmt.Errorf("%s: item at index %d (id=%s): %s differs from %s %q", source.file, index, strVal(item["id"]), field, kind, referenceID)
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
