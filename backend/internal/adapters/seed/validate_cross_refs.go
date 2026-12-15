package seed

import (
	"fmt"
)

func validateCrossFileRefs(seedDataDir, profile string) error {
	if profile == "" {
		profile = DefaultSeedProfile
	}
	tenantIDs, err := loadIDSetMerged(seedDataDir, profile, "tenant/tenants.json")
	if err != nil {
		return err
	}
	companyIDs, err := loadIDSetMerged(seedDataDir, profile, "tenant/companies.json")
	if err != nil {
		return err
	}
	companyTenantByID, err := loadCompanyTenantMapMerged(seedDataDir, profile, "tenant/companies.json")
	if err != nil {
		return err
	}

	users, err := loadAllUsers(seedDataDir, profile)
	if err != nil {
		return fmt.Errorf("users.json: %w", err)
	}

	userIDs := make(map[string]bool, len(users))
	for _, u := range users {
		if id, ok := u["id"].(string); ok && id != "" {
			userIDs[id] = true
		}
	}

	for i, u := range users {
		tid := strVal(u["tenant_id"])
		if tid != "" && tenantIDs != nil && !tenantIDs[tid] {
			return fmt.Errorf(
				"users.json: user at index %d (id=%s): tenant_id %q not found in tenants.json",
				i,
				strVal(u["id"]),
				tid,
			)
		}
		cid := strVal(u["default_company_id"])
		if cid != "" && companyIDs != nil && !companyIDs[cid] {
			return fmt.Errorf(
				"users.json: user at index %d (id=%s): default_company_id %q not found in companies.json",
				i,
				strVal(u["id"]),
				cid,
			)
		}
	}

	roles, err := loadAllUserRoles(seedDataDir, profile)
	if err != nil {
		return err
	}
	for i, r := range roles {
		if _, ok := r["user_id"]; ok {
			return fmt.Errorf(
				"user_roles.json: role at index %d (id=%s): remove obsolete user_id field; use auth_user_id only",
				i,
				strVal(r["id"]),
			)
		}
		uid := strVal(r["auth_user_id"])
		if uid == "" {
			return fmt.Errorf("user_roles.json: role at index %d (id=%s): auth_user_id is required", i, strVal(r["id"]))
		}
		if !userIDs[uid] {
			return fmt.Errorf(
				"user_roles.json: role at index %d (id=%s): auth_user_id %q not found in users.json",
				i,
				strVal(r["id"]),
				uid,
			)
		}
		tid := strVal(r["tenant_id"])
		if tid != "" && tenantIDs != nil && !tenantIDs[tid] {
			return fmt.Errorf(
				"user_roles.json: role at index %d (id=%s): tenant_id %q not found in tenants.json",
				i,
				strVal(r["id"]),
				tid,
			)
		}
		cid := strVal(r["company_id"])
		if cid != "" && companyIDs != nil && !companyIDs[cid] {
			return fmt.Errorf(
				"user_roles.json: role at index %d (id=%s): company_id %q not found in companies.json",
				i,
				strVal(r["id"]),
				cid,
			)
		}
		if tid != "" && cid != "" && companyTenantByID[cid] != "" && companyTenantByID[cid] != tid {
			return fmt.Errorf(
				"user_roles.json: role at index %d (id=%s): company_id %q belongs to tenant_id %q, but record has tenant_id %q",
				i,
				strVal(r["id"]),
				cid,
				companyTenantByID[cid],
				tid,
			)
		}
	}

	if err := validateUserRolesJSON(roles); err != nil {
		return err
	}
	if err := validateUserRoleDuplicateScopes(roles); err != nil {
		return err
	}
	if err := validateUserRoleDuplicateDefaults(roles); err != nil {
		return err
	}
	if err := validateUserRoleCoverage(users, roles); err != nil {
		return err
	}

	return nil
}

// validateTenantModulesTenantCompanyRefs ensures tenant_modules.tenant_id and company_id reference valid tenants and companies.
