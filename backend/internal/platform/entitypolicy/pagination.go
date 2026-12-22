package entitypolicy

import (
	"fmt"
	"strings"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// DefaultSortFields are safe, typically indexed columns for list ordering.
var DefaultSortFields = []string{"id", "name", "created_at", "updated_at"}

// DefaultIndexedFilterFields are filter keys that are indexed on most tenant tables.
var DefaultIndexedFilterFields = []string{
	"id", "tenant_id", "company_id", "status", "created_at", "updated_at",
	"deleted_at", "archived", "name", "number",
}

// MergeDefaultFilterFields returns platform default filter keys plus extras (deduped).
func MergeDefaultFilterFields(extra ...string) []string {
	return mergeFieldList(DefaultIndexedFilterFields, extra...)
}

// MergeDefaultSortFields returns platform default sort keys plus extras (deduped).
func MergeDefaultSortFields(extra ...string) []string {
	return mergeFieldList(DefaultSortFields, extra...)
}

func mergeFieldList(base []string, extra ...string) []string {
	seen := make(map[string]struct{}, len(base)+len(extra))
	out := make([]string, 0, len(base)+len(extra))
	for _, f := range base {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		out = append(out, f)
	}
	for _, f := range extra {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if _, ok := seen[f]; ok {
			continue
		}
		seen[f] = struct{}{}
		out = append(out, f)
	}
	return out
}

// AllowedSortFields returns the allowlist for sort tokens on an entity.
func AllowedSortFields(entity string) []string {
	if fields := GetBehavior(entity).AllowedSortFields; len(fields) > 0 {
		return fields
	}
	return DefaultSortFields
}

// IsAllowedSortField reports whether field may be used in ORDER BY for entity.
func IsAllowedSortField(entity, field string) bool {
	field = strings.TrimSpace(field)
	if field == "" {
		return false
	}
	for _, allowed := range AllowedSortFields(entity) {
		if field == allowed {
			return true
		}
	}
	return false
}

// AllowedFilterFields returns indexed filter keys permitted for list/filter queries.
func AllowedFilterFields(entity string) []string {
	if fields := GetBehavior(entity).AllowedFilterFields; len(fields) > 0 {
		return fields
	}
	return DefaultIndexedFilterFields
}

// customFieldPrefix is customfields.Prefix, which this package cannot import.
const customFieldPrefix = "custom_fields."

// ValidateFilterFields rejects filter keys that are not in the entity allowlist.
// Special query-engine keys (include_deleted, JSON paths) are ignored.
func ValidateFilterFields(entity string, filters map[string]any) error {
	if len(filters) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(AllowedFilterFields(entity)))
	for _, f := range AllowedFilterFields(entity) {
		allowed[f] = true
	}
	var bad []string
	for key := range filters {
		if isSpecialFilterKey(key) {
			continue
		}
		if !allowed[strings.TrimSpace(key)] {
			bad = append(bad, key)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	return apperr.BadRequest(fmt.Sprintf(
		"unindexed or unsupported filter field(s) for %q: %s",
		entity, strings.Join(bad, ", "),
	))
}

// isSpecialFilterKey reports filter keys handled outside the entity allowlist.
func isSpecialFilterKey(key string) bool {
	switch key {
	case "include_deleted", "only_deleted", "include_archived", "include_archived_products":
		return true
	}
	if strings.Contains(key, "->>") {
		return true
	}
	// A field of the company's own: the repository checks it against the
	// company's definitions and refuses one that is not there.
	if strings.HasPrefix(key, customFieldPrefix) {
		return true
	}
	// JSONB containment paths (GIN-indexed); see migration 000172_metadata_expression_indexes.
	if key == "metadata" || strings.HasPrefix(key, "raw_payload.") || strings.HasPrefix(key, "metadata.") {
		return true
	}
	return false
}

// StableGroupByFields are group_by columns that yield deterministic bucket pages.
var StableGroupByFields = map[string]bool{
	"id": true, "status": true, "category_id": true, "created_at": true,
	"updated_at": true, "tenant_id": true, "company_id": true,
}

// ValidateGroupByStability ensures grouped facet queries use stable keys.
func ValidateGroupByStability(groupBy string, groupBuckets bool) error {
	groupBy = strings.TrimSpace(groupBy)
	if !groupBuckets || groupBy == "" {
		return nil
	}
	if StableGroupByFields[groupBy] || groupBy == "id" {
		return nil
	}
	return apperr.BadRequest(fmt.Sprintf(
		"group_by %q is not stable for bucket pagination; use id or an indexed facet field",
		groupBy,
	))
}
