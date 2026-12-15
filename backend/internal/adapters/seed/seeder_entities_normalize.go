package seed

import (
	"fmt"
	"strings"
)

func clearServiceCreatedByIDs(records []map[string]any) {
	for _, rec := range records {
		if cbi, ok := rec["created_by_id"].(string); ok && strings.HasPrefix(cbi, "service_") {
			rec["created_by_id"] = nil
		}
	}
}

func stripSeedMetadataKeys(records []map[string]any) {
	for _, rec := range records {
		for k := range rec {
			if strings.HasPrefix(k, "_") {
				delete(rec, k)
			}
		}
	}
}

func quoteSeedIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func moveSeedIDFirst(keys []string) []string {
	idIdx := -1
	for i, k := range keys {
		if k == "id" {
			idIdx = i
			break
		}
	}
	if idIdx <= 0 {
		return keys
	}
	out := make([]string, 0, len(keys))
	out = append(out, "id")
	out = append(out, keys[:idIdx]...)
	out = append(out, keys[idIdx+1:]...)
	return out
}

func seedUpsertFragments(keys []string) (quotedCols, placeholders, updates []string) {
	quotedCols = make([]string, len(keys))
	placeholders = make([]string, len(keys))
	updates = make([]string, 0, len(keys))
	for i, k := range keys {
		quoted := quoteSeedIdent(k)
		quotedCols[i] = quoted
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		if k != "id" {
			updates = append(updates, fmt.Sprintf("%s = EXCLUDED.%s", quoted, quoted))
		}
	}
	return quotedCols, placeholders, updates
}
