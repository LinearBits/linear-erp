package repository

import (
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func UserRoleEffectiveAt(row map[string]any, now time.Time) bool {
	if active, exists := row["is_active"]; exists && !conv.ToBool(active) {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(row["status"])))
	if status != "" && status != "active" {
		return false
	}
	if start, present, valid := userRoleTime(row["valid_from"]); present && (!valid || start.After(now)) {
		return false
	}
	if end, present, valid := userRoleTime(row["expires_at"]); present && (!valid || !end.After(now)) {
		return false
	}
	return true
}

func userRoleTime(value any) (time.Time, bool, bool) {
	if value == nil {
		return time.Time{}, false, true
	}
	switch typed := value.(type) {
	case time.Time:
		return typed, true, true
	case *time.Time:
		if typed == nil {
			return time.Time{}, false, true
		}
		return *typed, true, true
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return time.Time{}, false, true
		}
		parsed, err := time.Parse(time.RFC3339, trimmed)
		return parsed, true, err == nil
	default:
		return time.Time{}, true, false
	}
}

// SelectEffectiveUserRole picks the highest-privilege effective assignment for
// scope from user_roles rows, and the company it resolved (the scope's, else
// the default or first landing company).
func SelectEffectiveUserRole(
	items []map[string]any,
	scope tenant.Scope,
	now time.Time,
) (map[string]any, string) {
	selectedCompanyID := strings.TrimSpace(scope.CompanyID)
	if selectedCompanyID == "" {
		selectedCompanyID = selectLandingCompany(items, now)
	}

	var best map[string]any
	bestLevel := 1000
	bestTenantWide := false
	bestID := ""
	for _, item := range items {
		if !UserRoleEffectiveAt(item, now) {
			continue
		}
		companyID := strings.TrimSpace(conv.AsString(item["company_id"]))
		tenantWide := companyID == ""
		if !tenantWide && companyID != selectedCompanyID {
			continue
		}
		roleType := strings.TrimSpace(conv.AsString(item["role_type"]))
		if roleType == "" {
			roleType = strings.TrimSpace(conv.AsString(item["base_role_type"]))
		}
		roleType = tenant.NormalizeRoleForScope(roleType, conv.AsString(item["tenant_id"]))
		level := platformauth.ResolverLevel(roleType)
		id := strings.TrimSpace(conv.AsString(item["id"]))
		if best == nil || level < bestLevel ||
			(level == bestLevel && tenantWide && !bestTenantWide) ||
			(level == bestLevel && tenantWide == bestTenantWide && id < bestID) {
			best = item
			bestLevel = level
			bestTenantWide = tenantWide
			bestID = id
		}
	}
	return best, selectedCompanyID
}

// selectLandingCompany picks the company a session without one starts in:
// the company of the person's strongest company role (a manager in one
// company and a cashier in another lands where they manage), then their
// default assignment, then the lowest company id.
func selectLandingCompany(items []map[string]any, now time.Time) string {
	selectedCompanyID, selectedID := "", ""
	selectedLevel, selectedDefault := 0, false
	for _, item := range items {
		if !UserRoleEffectiveAt(item, now) {
			continue
		}
		companyID := strings.TrimSpace(conv.AsString(item["company_id"]))
		if companyID == "" {
			continue
		}
		roleType := strings.TrimSpace(conv.AsString(item["role_type"]))
		if roleType == "" {
			roleType = strings.TrimSpace(conv.AsString(item["base_role_type"]))
		}
		level := platformauth.ResolverLevel(tenant.NormalizeRoleForScope(roleType, conv.AsString(item["tenant_id"])))
		isDefault := conv.ToBool(item["is_default"])
		id := strings.TrimSpace(conv.AsString(item["id"]))
		better := selectedCompanyID == "" || level < selectedLevel ||
			(level == selectedLevel && isDefault && !selectedDefault) ||
			(level == selectedLevel && isDefault == selectedDefault &&
				(companyID < selectedCompanyID || (companyID == selectedCompanyID && id < selectedID)))
		if better {
			selectedCompanyID, selectedID = companyID, id
			selectedLevel, selectedDefault = level, isDefault
		}
	}
	return selectedCompanyID
}
