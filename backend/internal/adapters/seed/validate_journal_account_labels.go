package seed

import (
	"errors"
	"fmt"
	"os"
)

func validateJournalAccountLabels(seedDataDir, profile string) error {
	accounts, err := LoadMergedJSON(seedDataDir, profile, "finance/chart_of_accounts.json")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("chart_of_accounts.json: %w", err)
	}
	byID := make(map[string]map[string]any, len(accounts))
	for _, account := range accounts {
		byID[strVal(account["id"])] = account
	}
	return forEachMergedSeedItems(seedDataDir, profile, "finance/journals.json", "finance/journals.json", func(index int, journal map[string]any) error {
		lines, ok := journal["entries"].([]any)
		if !ok {
			return fmt.Errorf("journals.json: item at index %d (id=%s): entries must be an array", index, strVal(journal["id"]))
		}
		for lineIndex, value := range lines {
			line, ok := value.(map[string]any)
			if !ok {
				return fmt.Errorf("journals.json: item at index %d (id=%s): line %d must be an object", index, strVal(journal["id"]), lineIndex)
			}
			accountID := strVal(line["account_id"])
			account, ok := byID[accountID]
			if !ok {
				return fmt.Errorf("journals.json: item at index %d (id=%s): line %d account %q not found", index, strVal(journal["id"]), lineIndex, accountID)
			}
			for _, field := range []string{"tenant_id", "company_id"} {
				if strVal(journal[field]) != strVal(account[field]) {
					return fmt.Errorf("journals.json: item at index %d (id=%s): line %d account %s differs", index, strVal(journal["id"]), lineIndex, field)
				}
			}
			for lineField, accountField := range map[string]string{"account_code": "account_code", "account_name": "account_name"} {
				if strVal(line[lineField]) != strVal(account[accountField]) {
					return fmt.Errorf("journals.json: item at index %d (id=%s): line %d %s differs from account %q", index, strVal(journal["id"]), lineIndex, lineField, accountID)
				}
			}
		}
		return nil
	})
}
