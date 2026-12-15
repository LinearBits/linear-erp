package repository

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A signup owner without a tenant reads with row-level security off and no
// tenant predicate. "Global" entities used to be readable in that state, which
// meant every tenant's roles, units, tax rules and templates by id or by list.
func TestTenantlessSetupAdminReadsOnlyItsOwnRowsAndTheModuleCatalogue(t *testing.T) {
	bootstrap := tenant.Scope{Role: "setup_admin", UserID: "u-new-owner"}
	refused := 0
	for _, entity := range []string{"Role", "UnitOfMeasure", "TaxRule", "TaskTemplate", "RoleTemplate", "CashTransactionReason", "Currency"} {
		if !entitypolicy.GetBehavior(normalizeEntityKey(entity)).Global {
			continue
		}
		refused++
		if err := validateReadScope(normalizeEntityKey(entity), bootstrap); err == nil {
			t.Errorf("%s: a tenant-less signup owner may read it with no tenant predicate", entity)
		}
	}
	if refused == 0 {
		t.Fatal("no global entity was checked")
	}
	for _, entity := range []string{"User", "UserRole", "Module"} {
		if err := validateReadScope(normalizeEntityKey(entity), bootstrap); err != nil {
			t.Errorf("%s: signup needs this read before a tenant exists: %v", entity, err)
		}
	}
	// With its tenant (after onboarding created it) the rule is the normal one.
	onboarded := tenant.Scope{Role: "setup_admin", UserID: "u-new-owner", TenantID: "t1", CompanyID: "c1"}
	for _, entity := range []string{"UnitOfMeasure", "TaskTemplate", "User", "Module"} {
		if err := validateReadScope(normalizeEntityKey(entity), onboarded); err != nil {
			t.Errorf("%s with a tenant: %v", entity, err)
		}
	}
	// The platform operator is unchanged.
	if err := validateReadScope(normalizeEntityKey("UnitOfMeasure"), tenant.Scope{Role: "platform_admin"}); err != nil {
		t.Errorf("platform operator: %v", err)
	}
}
