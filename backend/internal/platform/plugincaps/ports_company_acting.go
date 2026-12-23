package plugincaps

import "context"

// CapCompanyActing is provided by auth: a report over several companies checks
// what its reader may see in each of them.
const CapCompanyActing = "auth.company_acting"

// CompanyActingPort answers for the caller in another of their companies.
type CompanyActingPort interface {
	// ActInCompany returns ctx carrying the caller's own roles in the company,
	// for permission checks and reads there. False when they hold none, and for
	// a caller bound to one company: a till, an API key, a customer or a
	// platform operator. companyID must be a company of the caller's tenant.
	ActInCompany(ctx context.Context, companyID string) (context.Context, bool)
}
