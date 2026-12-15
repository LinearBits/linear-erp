package seed

import "github.com/LinearBits/linear-erp/internal/platform/tenant"

// Stable development seed identifiers for live API smoke tests against a user-seeded DB.
// Sources: docs/backend/seed/data-README.md and NOOR-SHOP seed JSON under db/seed/data/tenants/LINEARBITS/.
const (
	DevNoorWorkspace = "noor"
	// DevCompanyAdminEmail is a development-only fixture account
	// (db/seed/data/development/tenants/LINEARBITS) that signs in with
	// SEED_DEV_USER_PASSWORD; production never seeds it.
	DevCompanyAdminEmail = "test.companyadmin@linearbits.com"
	DevSampleCustomerID  = "97ce6f6e-e4ff-4575-aca3-352d10399fb9"
)

// DevTenantUUID returns the configured development tenant id (LINEARBITS_TENANT_ID).
func DevTenantUUID() string {
	return tenant.DevTenantID()
}

// DevNoorCompanyID returns the configured Noor Shop company id (LINEARBITS_COMPANY_ID).
func DevNoorCompanyID() string {
	return tenant.DevNoorCompanyID()
}
