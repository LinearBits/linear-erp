package seed

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func linearBitsCompaniesDir(seedRoot string) string {
	for _, r := range seedDataRoots(seedRoot) {
		p := filepath.Join(r, SharedTenantsDir, "LINEARBITS")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// requireLinearBitsSeedBundle skips fixture-bundle integrity tests when the
// internal LINEARBITS bundle is unavailable (neither local nor in ../linear-private).
func requireLinearBitsSeedBundle(t *testing.T, profile string) string {
	t.Helper()
	root, err := AutoDetectSeedDataDir(profile)
	if err != nil {
		t.Skipf("seed data dir not available: %v", err)
	}
	if linearBitsCompaniesDir(root) == "" {
		t.Skip("LINEARBITS shared bundle omitted (e.g. OSS source export)")
	}
	return root
}

// TestSeedCompleteness_DevelopmentProfile ensures every registered SeedStep and stub step
// resolves to at least one record when merged under the development profile.
func TestSeedCompleteness_DevelopmentProfile(t *testing.T) {
	root := requireLinearBitsSeedBundle(t, DefaultSeedProfile)

	steps := SeedSteps(DefaultSeedProfile)
	if len(steps) == 0 {
		t.Fatal("expected SeedSteps to return steps")
	}

	// Steps the development profile seeds no rows for, and why.
	allowedEmpty := map[string]string{
		// Custom-role grants are written when an admin creates a custom role;
		// the dev seed has no custom roles (company roles carry their own
		// permissions).
		"role_permissions.json": "no custom roles",
		// Company templates are created by people using the studio; the seeded
		// ones were the thin automation starters (dropped in 000227).
		"ops/workflow_templates.json": "company templates are user-made",
	}
	// Steps only the LinearBits bundle may leave empty: it is refreshed from
	// its live database, which holds no tax rules and no documents. Each of
	// its companies still carries the file, and any other development tenant
	// must seed rows for it.
	emptyInLinearBits := map[string]string{
		"tax/tax_rules.json":         "the LinearBits tenant defines no tax rules",
		"ops/documents.json":         "the LinearBits tenant has no documents",
		"ops/document_versions.json": "the LinearBits tenant has no documents",
	}
	layout, err := discoverSeedLayout(root, DefaultSeedProfile)
	if err != nil {
		t.Fatal(err)
	}
	onlyLinearBits := true
	for _, scope := range layout.scopes {
		if !strings.HasPrefix(scope.label, "tenants/LINEARBITS") {
			onlyLinearBits = false
		}
	}
	companies, _ := filepath.Glob(filepath.Join(linearBitsCompaniesDir(root), "companies", "*"))
	var empty []string
	for _, step := range steps {
		if _, ok := allowedEmpty[step.FileName]; ok {
			continue
		}
		if _, ok := emptyInLinearBits[step.FileName]; ok {
			for _, company := range companies {
				if _, err := os.Stat(filepath.Join(company, filepath.FromSlash(step.FileName))); err != nil {
					t.Errorf("LinearBits company %s no longer carries %s", filepath.Base(company), step.FileName)
				}
			}
			if onlyLinearBits {
				continue
			}
		}
		merged, err := loadStepRecordsForCompleteness(root, DefaultSeedProfile, step)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				empty = append(empty, step.FileName+" (missing)")
				continue
			}
			t.Fatalf("load %s: %v", step.FileName, err)
		}
		if len(merged) == 0 {
			empty = append(empty, step.FileName)
		}
	}

	if len(empty) > 0 {
		t.Fatalf("development profile has %d empty SeedSteps:\n  - %s", len(empty), joinLines(empty))
	}
}

func TestSeedCompleteness_ProductionCatalog(t *testing.T) {
	root := requireLinearBitsSeedBundle(t, ProductionSeedProfile)
	requiredRows := map[string]bool{
		"modules": true, "roles": true, "currencies": true,
		"unit_of_measures": true, "cash_transaction_reasons": true,
		"role_templates": true, "task_templates": true,
	}
	for _, step := range SeedSteps(ProductionSeedProfile) {
		rows, err := LoadMergedJSON(root, ProductionSeedProfile, step.FileName)
		if err != nil {
			t.Errorf("production %s: %v", step.FileName, err)
			continue
		}
		if requiredRows[step.Name] && len(rows) == 0 {
			t.Errorf("production %s is empty", step.FileName)
		}
	}
}

func TestSeedCompleteness_DevelopmentLoyaltyLedgerIDsAreUniqueAcrossCompanies(t *testing.T) {
	root := requireLinearBitsSeedBundle(t, DefaultSeedProfile)
	assertSeedIDsUniqueAcrossCompanies(t, root, loyaltyLedgersFile, "loyalty ledger row")
	assertSeedIDsUniqueAcrossCompanies(t, root, loyaltyAccountsFile, "loyalty account")
}

func TestSeedCompleteness_DevelopmentLoyaltyStaysInCompanyAndAddsUp(t *testing.T) {
	root := requireLinearBitsSeedBundle(t, DefaultSeedProfile)
	for _, check := range []func(string, string) error{validateLoyaltyCompanyRefs, validateLoyaltyLedgerContinuity, validateLoyaltyCustomerBalances} {
		if err := check(root, DefaultSeedProfile); err != nil {
			t.Fatal(err)
		}
	}
}

func assertSeedIDsUniqueAcrossCompanies(t *testing.T, root, filename, entityName string) {
	t.Helper()
	records, err := LoadMergedJSON(root, DefaultSeedProfile, filename)
	if err != nil {
		t.Fatal(err)
	}

	companyByID := make(map[string]string, len(records))
	for _, record := range records {
		id, _ := record["id"].(string)
		companyID, _ := record["company_id"].(string)
		if id == "" {
			t.Fatalf("development %s seed has an empty id", entityName)
		}
		if priorCompany, exists := companyByID[id]; exists {
			t.Fatalf("development %s id %q is shared by companies %q and %q", entityName, id, priorCompany, companyID)
		}
		companyByID[id] = companyID
	}
}

func loadStepRecordsForCompleteness(root, profile string, step SeedStep) ([]map[string]any, error) {
	return LoadMergedJSON(root, profile, step.FileName)
}

func joinLines(items []string) string {
	if len(items) == 0 {
		return ""
	}
	out := items[0]
	for i := 1; i < len(items); i++ {
		out += "\n  - " + items[i]
	}
	return out
}
