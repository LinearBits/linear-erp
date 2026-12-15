// Package entitypolicy classifies entities for archive-not-delete and void-only behavior.
// See backend/docs/archive-vs-delete-policy.md.
package entitypolicy

// DefaultExcludeArchivedInList returns true if list should default to excluding archived rows.
func DefaultExcludeArchivedInList(entity string) bool {
	return IsArchivable(entity)
}

// includeArchivedFilterKey is a list hint (not a table column). It must be
// stripped before dynamic SQL so filters like include_archived=true are not
// emitted as WHERE include_archived = $1.
const includeArchivedFilterKey = "include_archived"

func omitIncludeArchivedFilter(filters map[string]any) map[string]any {
	if filters == nil {
		return nil
	}
	if _, ok := filters[includeArchivedFilterKey]; !ok {
		return filters
	}
	out := make(map[string]any, len(filters)-1)
	for k, v := range filters {
		if k == includeArchivedFilterKey {
			continue
		}
		out[k] = v
	}
	return out
}

// ApplyDefaultArchivedFilter injects archived=false into filters for entities
// that have an archived column, unless the caller has already specified an
// archived filter or set include_archived=true.
func ApplyDefaultArchivedFilter(entity string, filters map[string]any) map[string]any {
	if !DefaultExcludeArchivedInList(entity) {
		return omitIncludeArchivedFilter(filters)
	}
	if _, hasArchived := filters["archived"]; hasArchived {
		return omitIncludeArchivedFilter(filters)
	}
	if include, _ := filters[includeArchivedFilterKey].(bool); include {
		return omitIncludeArchivedFilter(filters)
	}
	// Copy so we don't mutate the caller's map.
	out := make(map[string]any, len(filters))
	for k, v := range filters {
		if k == includeArchivedFilterKey {
			continue
		}
		out[k] = v
	}
	out["archived"] = false
	return out
}
