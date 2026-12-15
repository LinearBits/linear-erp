package service

import "github.com/LinearBits/linear-erp/internal/platform/crud"

// filterInventoryList is the mock repository list filter: equality and $in.
func filterInventoryList(entity string, filters map[string]any, items []map[string]any) []map[string]any {
	var out []map[string]any
	for _, it := range items {
		match := true
		for k, want := range filters {
			if k == "__fields" || k == "__skip_total" {
				continue
			}
			if want == nil || crud.Stringify(want) == "" {
				continue
			}
			if wMap, ok := want.(map[string]any); ok {
				if inVal, ok := wMap["$in"]; ok {
					found := false
					itemVal := crud.Stringify(it[k])
					if list, ok := inVal.([]string); ok {
						for _, val := range list {
							if itemVal == val {
								found = true
								break
							}
						}
					} else if list, ok := inVal.([]any); ok {
						for _, val := range list {
							if itemVal == crud.Stringify(val) {
								found = true
								break
							}
						}
					}
					if !found {
						match = false
						break
					}
					continue
				}
			}
			if crud.Stringify(it[k]) != crud.Stringify(want) {
				match = false
				break
			}
		}
		if match {
			out = append(out, it)
		}
	}
	return out
}
