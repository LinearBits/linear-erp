package capabilities

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type companyActingPort struct{ authorizationPort }

// NewCompanyActingPort answers for the caller in their other companies.
func NewCompanyActingPort(repo plugincaps.CRUDPort) plugincaps.CompanyActingPort {
	return &companyActingPort{authorizationPort{repo: repo}}
}

// ActInCompany implements plugincaps.CompanyActingPort.
func (p *companyActingPort) ActInCompany(ctx context.Context, companyID string) (context.Context, bool) {
	caller := tenant.FromContext(ctx)
	if companyID = strings.TrimSpace(companyID); companyID == "" || caller.UserID == "" || caller.TenantID == "" {
		return ctx, false
	}
	if companyID == caller.CompanyID {
		return ctx, true
	}
	if caller.TillRegisterID != "" || caller.ImpersonatorID != "" || caller.DelegatedPlatformOperator || caller.CustomerID != "" ||
		caller.HasRole(func(role string) bool { return role == "api_key" || role == "customer" }) {
		return ctx, false
	}
	return p.scopeForUser(ctx, caller.UserID, caller.TenantID, companyID)
}
