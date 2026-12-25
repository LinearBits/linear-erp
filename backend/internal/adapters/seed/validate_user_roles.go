package seed

import (
	"fmt"
	"strings"
)

// validSeedRoleTypes returns role_type values allowed in user_roles.json.
// Keep in sync with platformauth roleRegistry.
func validSeedRoleTypes() map[string]struct{} {
	return map[string]struct{}{
		"platform_admin": {}, "tenant_admin": {}, "company_admin": {}, "manager": {},
		"supervisor": {}, "cashier": {}, "viewer": {}, "admin": {}, "owner": {},
		"accountant": {}, "inventory_manager": {}, "sales_rep": {}, "inventory_staff": {},
		"inventory_clerk": {}, "read_only": {}, "customer": {}, "setup_admin": {}, "custom": {}, "employee": {},
	}
}

func loadAllUserRoles(seedDataDir, profile string) ([]map[string]any, error) {
	roles, err := loadAuthRecords(seedDataDir, profile, "user_roles.json", false, nil)
	if err != nil {
		return nil, fmt.Errorf("user_roles.json: %w", err)
	}
	return roles, nil
}

func userRoleScopeKey(authUserID, companyID, roleType string) string {
	return authUserID + "|" + strings.TrimSpace(companyID) + "|" + strings.ToLower(strings.TrimSpace(roleType))
}

func validateUserRolesJSON(roles []map[string]any) error {
	valid := validSeedRoleTypes()
	for i, r := range roles {
		roleType := strings.ToLower(strings.TrimSpace(strVal(r["role_type"])))
		if roleType == "" {
			return fmt.Errorf(
				"user_roles.json: role at index %d (id=%s): role_type is required",
				i,
				strVal(r["id"]),
			)
		}
		if _, ok := valid[roleType]; !ok {
			return fmt.Errorf(
				"user_roles.json: role at index %d (id=%s): unknown role_type %q",
				i,
				strVal(r["id"]),
				roleType,
			)
		}
	}
	return nil
}

// validateUserRoleDuplicateScopes refuses the same role twice for one user in
// one company. Several different roles are fine.
func seedUserRoleMemberID(r map[string]any) string {
	if id := strVal(r["member_id"]); id != "" {
		return id
	}
	return strVal(r["auth_user_id"])
}

func validateUserRoleDuplicateScopes(roles []map[string]any) error {
	type scopeEntry struct {
		id  string
		src int
	}
	byScope := map[string][]scopeEntry{}
	for i, r := range roles {
		uid := seedUserRoleMemberID(r)
		if uid == "" {
			continue
		}
		key := userRoleScopeKey(uid, strVal(r["company_id"]), strVal(r["role_type"]))
		byScope[key] = append(byScope[key], scopeEntry{id: strVal(r["id"]), src: i})
	}
	for key, entries := range byScope {
		if len(entries) <= 1 {
			continue
		}
		ids := make([]string, len(entries))
		for j, e := range entries {
			ids[j] = e.id
		}
		return fmt.Errorf(
			"user_roles.json: duplicate scope member_id|company_id|role_type=%q with different ids: %v (give each role once per company)",
			key,
			ids,
		)
	}
	return nil
}

func userRoleDefaultKey(authUserID, tenantID string) string {
	return authUserID + "|" + strings.TrimSpace(tenantID)
}

func isSeedDefault(r map[string]any) bool {
	v, ok := r["is_default"].(bool)
	return ok && v
}

func validateUserRoleDuplicateDefaults(roles []map[string]any) error {
	byKey := map[string][]string{}
	for _, r := range roles {
		if !isSeedDefault(r) {
			continue
		}
		uid := seedUserRoleMemberID(r)
		if uid == "" {
			continue
		}
		key := userRoleDefaultKey(uid, strVal(r["tenant_id"]))
		byKey[key] = append(byKey[key], strVal(r["id"]))
	}
	for key, ids := range byKey {
		if len(ids) <= 1 {
			continue
		}
		return fmt.Errorf(
			"user_roles.json: multiple is_default=true rows for member_id|tenant_id=%q: %v (one default per tenant)",
			key,
			ids,
		)
	}
	return nil
}

func validateUserRoleCoverage(users, roles []map[string]any) error {
	assigned := map[string]bool{}
	for _, r := range roles {
		if uid := seedUserRoleMemberID(r); uid != "" {
			assigned[uid] = true
		}
	}
	var orphans []string
	for _, u := range users {
		id := strVal(u["id"])
		if id == "" {
			continue
		}
		if !assigned[id] {
			email := normalizeEmail(strVal(u["email"]))
			if email != "" {
				orphans = append(orphans, fmt.Sprintf("%s (%s)", id, email))
			} else {
				orphans = append(orphans, id)
			}
		}
	}
	if len(orphans) > 0 {
		return fmt.Errorf(
			"user_roles.json: %d user(s) have no user_roles assignment: %s",
			len(orphans),
			strings.Join(orphans, ", "),
		)
	}
	return nil
}
