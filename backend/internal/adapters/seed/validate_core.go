package seed

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func readMergedFile(seedDataDir, profile, filename string) ([]byte, error) {
	items, err := LoadMergedJSON(seedDataDir, profile, filename)
	if err != nil {
		return nil, err
	}
	return json.Marshal(items)
}

// ValidateSeedFiles checks users.json and profile JSON files for valid JSON and required fields.
// Does not connect to the database. seedDataDir is the directory containing users.json and profile subdirs

func ValidateSeedFiles(seedDataDir string, profile string) error {
	if seedDataDir == "" {
		seedDataDir = os.Getenv("SEED_DATA_DIR")
	}
	if seedDataDir == "" {
		cwd, _ := os.Getwd()
		for _, base := range []string{"", "backend"} {
			dir := filepath.Join(cwd, base, "db", "seed", "data")
			if _, err := os.Stat(dir); err == nil {
				seedDataDir = dir
				break
			}
		}
	}
	if seedDataDir == "" {
		return fmt.Errorf("validate: SEED_DATA_DIR not set and db/seed/data not found")
	}

	if profile == "" {
		profile = DefaultSeedProfile
	}
	dataProf := dataProfile(profile)

	// Validate all users (platform/ + auth/) using the combined loader.
	allUsersRaw, usersErr := loadAllUsers(seedDataDir, profile)
	if usersErr != nil {
		return fmt.Errorf("validate: %w", usersErr)
	}
	if err := ValidateUsersJSON(allUsersRaw); err != nil {
		return err
	}

	profileDir := filepath.Join(seedDataDir, dataProf)
	// Validate profile JSON files
	//nolint:gosec // G703: local seed validation directory check.
	if _, err := os.Stat(profileDir); os.IsNotExist(err) {
		return fmt.Errorf("validate: profile directory not found: %s", profileDir)
	}
	if err := ensureRequiredProfileFiles(seedDataDir, profile); err != nil {
		return err
	}
	// Schema validation: required fields and types for each seed file type
	schemaValidators := []struct {
		name string
		fn   func(string, []byte) error
	}{
		{"modules.json", validateModulesSchema},
		{"tenant/tenants.json", validateTenantsSchema},
		{"tenant/companies.json", validateCompaniesSchema},
		{"inventory/warehouses.json", validateWarehousesSchema},
		{"pos/registers.json", validateRegistersSchema},
		{"catalog/categories.json", validateCategoriesSchema},
		{"catalog/brands.json", validateBrandsSchema},
		{"tenant/tenant_modules.json", validateTenantModulesSchema},
		{"auth/roles.json", validateRolesSchema},
		{"catalog/products.json", validateProductsSchema},
		{"catalog/product_variants.json", validateProductVariantsSchema},
		{"pos/sales.json", validateSalesSchema},
		{"hr/employees.json", validateEmployeesSchema},
	}
	for _, v := range schemaValidators {
		data, err := readMergedFile(seedDataDir, profile, v.name)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("%s: read: %w", v.name, err)
		}
		if err := v.fn(v.name, data); err != nil {
			return err
		}
	}

	if err := validateSeedFileCoverage(seedDataDir, profile); err != nil {
		return err
	}
	if err := validateCatalogAndStaffQuality(seedDataDir, profile); err != nil {
		return err
	}
	return validateSeedReferentialIntegrity(seedDataDir, profile)
}

func ensureRequiredProfileFiles(seedDataDir, profile string) error {
	required := []string{"modules.json", "tenant/tenants.json", "tenant/companies.json"}
	for _, name := range required {
		if _, err := LoadMergedJSON(seedDataDir, profile, name); err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("validate: missing required seed file %s", name)
			}
			return fmt.Errorf("validate: check %s: %w", name, err)
		}
	}
	return nil
}

// validateNoDuplicateIDs checks within each file and across an entity's merged sources.
func validateNoDuplicateIDs(seedDataDir, profile string) error {
	layout, err := discoverSeedLayout(seedDataDir, profile)
	if err != nil {
		return err
	}
	for _, filename := range []string{"users.json", "user_roles.json"} {
		if err := validateSourceIDs(seedDataDir, "", layout.authSources(filename)); err != nil {
			return err
		}
	}

	steps, err := seedStepsFromRoot(seedDataDir, profile)
	if err != nil {
		return fmt.Errorf("validate seed steps: %w", err)
	}
	entityNames := make(map[string]struct{}, len(steps))
	for _, step := range steps {
		entityNames[step.FileName] = struct{}{}
	}
	entityFiles := make([]string, 0, len(entityNames))
	for name := range entityNames {
		entityFiles = append(entityFiles, name)
	}
	sort.Strings(entityFiles)
	for _, name := range entityFiles {
		entity := name
		if name == "auth/users.json" {
			entity = "" // Companies can seed the same identity independently.
		}
		if err := validateSourceIDs(seedDataDir, entity, layout.entitySources(name)); err != nil {
			return err
		}
	}
	return nil
}

func validateSourceIDs(seedDataDir, entity string, sources []jsonArraySource) error {
	var mergedIDs map[string]struct{}
	if entity != "" {
		mergedIDs = make(map[string]struct{})
	}
	var firstDuplicate string
	for _, src := range sources {
		items, _, err := loadJSONArraySource(seedDataDir, src)
		if err != nil {
			return err
		}
		fileIDs := make(map[string]int, len(items))
		for index, item := range items {
			id, _ := item["id"].(string)
			if id == "" {
				continue
			}
			if previous, ok := fileIDs[id]; ok {
				return fmt.Errorf("%s: duplicate id %q at index %d (first at %d)", src.Label, id, index, previous)
			}
			fileIDs[id] = index
			if mergedIDs != nil && firstDuplicate == "" {
				if _, exists := mergedIDs[id]; exists {
					firstDuplicate = id
				}
				mergedIDs[id] = struct{}{}
			}
		}
	}
	if firstDuplicate != "" {
		return fmt.Errorf("%s: duplicate id %q across seed sources", entity, firstDuplicate)
	}
	return nil
}

// validateTenantModulesRefs ensures tenant_modules.json references only module IDs from modules.json.
func validateTenantModulesRefs(seedDataDir, profile string) error {
	modData, err := readMergedFile(seedDataDir, profile, "modules.json")
	if err != nil {
		if os.IsNotExist(err) {
			if _, tmErr := LoadMergedJSON(seedDataDir, profile, "tenant/tenant_modules.json"); tmErr == nil {
				return fmt.Errorf("tenant_modules.json: modules.json is required when tenant_modules.json exists")
			}
			return nil
		}
		return fmt.Errorf("modules.json: read: %w", err)
	}
	tmData, err := readMergedFile(seedDataDir, profile, "tenant/tenant_modules.json")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("tenant_modules.json: read: %w", err)
	}
	if len(tmData) == 0 {
		return nil
	}
	var modules []struct {
		ID   string `json:"id"`
		Code string `json:"code"`
	}
	if err := json.Unmarshal(modData, &modules); err != nil {
		return fmt.Errorf("modules.json: invalid JSON: %w", err)
	}
	validIDs := make(map[string]bool)
	moduleCodeByID := make(map[string]string, len(modules))
	for _, m := range modules {
		validIDs[m.ID] = true
		moduleCodeByID[m.ID] = strings.ToLower(strings.TrimSpace(m.Code))
	}
	var tenantMods []struct {
		ModuleID   string `json:"module_id"`
		ModuleCode string `json:"module_code"`
	}
	if err := json.Unmarshal(tmData, &tenantMods); err != nil {
		return fmt.Errorf("tenant_modules.json: invalid JSON: %w", err)
	}
	for i, tm := range tenantMods {
		if tm.ModuleID != "" && !validIDs[tm.ModuleID] {
			return fmt.Errorf("tenant_modules.json: module_id %q does not exist in modules.json", tm.ModuleID)
		}
		if tm.ModuleID != "" && tm.ModuleCode != "" {
			expected := moduleCodeByID[tm.ModuleID]
			actual := strings.ToLower(strings.TrimSpace(tm.ModuleCode))
			if expected != "" && actual != expected {
				return fmt.Errorf(
					"tenant_modules.json: item at index %d: module_code %q does not match modules.json code %q for module_id %q",
					i,
					tm.ModuleCode,
					expected,
					tm.ModuleID,
				)
			}
		}
	}
	return nil
}
