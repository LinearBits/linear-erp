package seed

import (
	"encoding/json"
	"fmt"
	"os"
)

func validateTenantModulesTenantCompanyRefs(seedDataDir, profile string) error {
	tenantIDs, err := loadIDSetMerged(seedDataDir, profile, "tenant/tenants.json")
	if err != nil {
		return err
	}
	companyIDs, err := loadIDSetMerged(seedDataDir, profile, "tenant/companies.json")
	if err != nil {
		return err
	}
	data, err := readMergedFile(seedDataDir, profile, "tenant/tenant_modules.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("tenant_modules.json: read: %w", err)
	}
	var items []map[string]any
	if err := json.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("tenant_modules.json: invalid JSON: %w", err)
	}
	for i, item := range items {
		tid := strVal(item["tenant_id"])
		if tid != "" && tenantIDs != nil && !tenantIDs[tid] {
			return fmt.Errorf(
				"tenant_modules.json: item at index %d (id=%s): tenant_id %q not found in tenants.json",
				i,
				strVal(item["id"]),
				tid,
			)
		}
		cid := strVal(item["company_id"])
		if cid != "" && companyIDs != nil && !companyIDs[cid] {
			return fmt.Errorf(
				"tenant_modules.json: item at index %d (id=%s): company_id %q not found in companies.json",
				i,
				strVal(item["id"]),
				cid,
			)
		}
	}
	return nil
}
