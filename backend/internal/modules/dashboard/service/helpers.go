package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// companyTimezone is the company's IANA timezone name, UTC when unset or
// unknown.
func companyTimezone(ctx context.Context, repo plugincaps.CRUDPort, companyID string) string {
	if repo == nil || strings.TrimSpace(companyID) == "" {
		return "UTC"
	}
	company, err := repo.Get(ctx, "Company", companyID)
	if err != nil || company == nil {
		return "UTC"
	}
	return validitywindow.Location(crud.Stringify(company["timezone"])).String()
}

// sanitizeFilterKeys drops filter keys that are not simple column identifiers,
// preventing injection of operator/path keys into the generic query.
func sanitizeFilterKeys(filters map[string]any) {
	for k := range filters {
		if !safeFilterKey(k) {
			delete(filters, k)
		}
	}
}

func safeFilterKey(k string) bool {
	if k == "" {
		return false
	}
	for _, r := range k {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return !strings.HasPrefix(k, "_")
}

// enforceScopeFilters re-applies tenant/company scope after caller filters are
// merged so clients cannot override isolation keys.
func enforceScopeFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	out := tenant.EnforceTenantScope(ctx, entity, filters)
	delete(out, "deleted_at")
	return out
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}
