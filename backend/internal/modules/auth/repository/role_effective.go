package repository

import (
	"cmp"
	"slices"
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

// EffectiveUserRoles are the assignments of user_roles rows in effect for
// scope, strongest first: the ones in the scope's company (else the default or
// first landing company, which is returned) and the ones covering every
// company. A person may do what any of them allows.
func EffectiveUserRoles(
	items []map[string]any,
	scope tenant.Scope,
	now time.Time,
) ([]map[string]any, string) {
	selectedCompanyID := strings.TrimSpace(scope.CompanyID)
	if selectedCompanyID == "" {
		selectedCompanyID = selectLandingCompany(items, now)
	}

	type ranked struct {
		row        map[string]any
		level      int
		tenantWide bool
		id         string
	}
	var found []ranked
	for _, item := range items {
		if !UserRoleEffectiveAt(item, now) {
			continue
		}
		companyID := strings.TrimSpace(conv.AsString(item["company_id"]))
		if companyID != "" && companyID != selectedCompanyID {
			continue
		}
		found = append(found, ranked{
			row: item, level: platformauth.ResolverLevel(assignmentRole(item)), tenantWide: companyID == "",
			id: strings.TrimSpace(conv.AsString(item["id"])),
		})
	}
	slices.SortFunc(found, func(a, b ranked) int {
		if a.level != b.level {
			return cmp.Compare(a.level, b.level)
		}
		if a.tenantWide != b.tenantWide {
			if a.tenantWide {
				return -1
			}
			return 1
		}
		return strings.Compare(a.id, b.id)
	})
	out := make([]map[string]any, len(found))
	for i, f := range found {
		out[i] = f.row
	}
	return out, selectedCompanyID
}

// assignmentRole is the role a user_roles row gives, by its own type or, for
// a row that stores none, its base type.
func assignmentRole(row map[string]any) string {
	roleType := strings.TrimSpace(conv.AsString(row["role_type"]))
	if roleType == "" {
		roleType = strings.TrimSpace(conv.AsString(row["base_role_type"]))
	}
	return tenant.NormalizeRoleForScope(roleType, conv.AsString(row["tenant_id"]))
}

// SelectEffectiveUserRole is the strongest of EffectiveUserRoles, and the
// company it resolved.
func SelectEffectiveUserRole(
	items []map[string]any,
	scope tenant.Scope,
	now time.Time,
) (map[string]any, string) {
	rows, companyID := EffectiveUserRoles(items, scope, now)
	if len(rows) == 0 {
		return nil, companyID
	}
	return rows[0], companyID
}

// RoleGrant is the access one user_roles row gives.
func RoleGrant(row map[string]any) tenant.RoleGrant {
	return tenant.RoleGrant{
		Role:         assignmentRole(row),
		RoleID:       strings.TrimSpace(conv.AsString(row["role_id"])),
		BaseRoleType: strings.TrimSpace(conv.AsString(row["base_role_type"])),
		CompanyID:    strings.TrimSpace(conv.AsString(row["company_id"])),
		WarehouseIDs: conv.AsStringList(row["warehouse_ids"]),
	}
}

// ResolveRoleIdentity combines the assignments in effect (EffectiveUserRoles)
// into the identity a session is built from: the strongest one and the others
// of the same tenant. An assignment without a tenant (a platform or
// onboarding role) never adds to a workspace role.
func ResolveRoleIdentity(rows []map[string]any, companyID string) *ResolvedRoleIdentity {
	if len(rows) == 0 {
		return nil
	}
	main := RoleGrant(rows[0])
	tenantID := strings.TrimSpace(conv.AsString(rows[0]["tenant_id"]))
	var others []tenant.RoleGrant
	for _, row := range rows[1:] {
		if tenantID == "" || strings.TrimSpace(conv.AsString(row["tenant_id"])) != tenantID {
			continue
		}
		g := RoleGrant(row)
		if !g.Same(main) && !slices.ContainsFunc(others, g.Same) {
			others = append(others, g)
		}
	}
	if grants := tenant.GrantsIn(main, others, companyID); len(grants) > 1 {
		others = grants[1:]
	} else {
		others = nil
	}
	return &ResolvedRoleIdentity{
		RoleType:     main.Role,
		BaseRoleType: main.BaseRoleType,
		CompanyID:    companyID,
		RoleID:       main.RoleID,
		WarehouseIDs: main.WarehouseIDs,
		Others:       others,
	}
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
		level := platformauth.ResolverLevel(assignmentRole(item))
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
