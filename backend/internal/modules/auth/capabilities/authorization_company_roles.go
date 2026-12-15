package capabilities

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (p *authorizationPort) activeUserRolesForCompany(ctx context.Context, tenantID, companyID string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	// UserRole reads without a company intentionally expose only tenant-wide
	// assignments. Query both scopes so an approver's company role stays visible.
	lookupCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	rows, err := p.repo.ListData(lookupCtx, "UserRole", filters, limit, offset)
	if err != nil || companyID == "" {
		return rows, err
	}
	companyCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID})
	companyRows, err := p.repo.ListData(companyCtx, "UserRole", filters, limit, offset)
	if err != nil {
		return nil, err
	}
	return append(rows, companyRows...), nil
}
