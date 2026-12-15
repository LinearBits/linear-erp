package tenant

import "os"

// DevTenantID returns the configured development tenant id (LINEARBITS_TENANT_ID).
func DevTenantID() string {
	return os.Getenv("LINEARBITS_TENANT_ID")
}

// DevNoorCompanyID returns the configured Noor Shop company id (LINEARBITS_COMPANY_ID).
func DevNoorCompanyID() string {
	return os.Getenv("LINEARBITS_COMPANY_ID")
}
