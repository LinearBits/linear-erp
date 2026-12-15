package plugincaps

import (
	"context"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// CRUDSystemLookup adapts platform.crud for system-domain reads without importing feature modules.
type CRUDSystemLookup struct {
	crud CRUDPort
}

// NewCRUDSystemLookup returns a SystemLookupPort backed by CRUDPort.
func NewCRUDSystemLookup(crud CRUDPort) SystemLookupPort {
	return &CRUDSystemLookup{crud: crud}
}

func (p *CRUDSystemLookup) GetCompany(ctx context.Context, tenantID, companyID string) (map[string]any, error) {
	row, err := crudGetRecord(ctx, p.crud, "Company", companyID, "company_id is required", "plugincaps.system.get_company_failed", "plugincaps.CRUDSystemLookup.GetCompany")
	if err != nil {
		return nil, err
	}
	if tenantID != "" {
		if got := crudStringify(row["tenant_id"]); got != "" && got != tenantID {
			return nil, apperr.NotFound("Company", companyID)
		}
	}
	return row, nil
}

func (p *CRUDSystemLookup) GetTenant(ctx context.Context, tenantID string) (map[string]any, error) {
	return crudGetRecord(ctx, p.crud, "Tenant", tenantID, "tenant_id is required", "plugincaps.system.get_tenant_failed", "plugincaps.CRUDSystemLookup.GetTenant")
}

func (p *CRUDSystemLookup) GetTenantByHosts(ctx context.Context, hosts []string) (map[string]any, error) {
	for _, host := range hosts {
		items, _, err := p.crud.List(ctx, "Tenant", map[string]any{"host": host}, 5, 0)
		if err != nil {
			logCRUDFailure(ctx, "plugincaps.system.get_tenant_by_hosts_failed", "plugincaps.CRUDSystemLookup.GetTenantByHosts", "crud_list", err)
			return nil, err
		}
		for _, row := range items {
			if crudStringify(row["host"]) == host {
				return row, nil
			}
		}
	}
	return nil, apperr.NotFoundMsg("tenant not found")
}

func (p *CRUDSystemLookup) ListTenants(ctx context.Context, limit, offset int32) ([]map[string]any, int64, error) {
	return crudListRecords(ctx, p.crud, "Tenant", "plugincaps.system.list_tenants_failed", "plugincaps.CRUDSystemLookup.ListTenants", nil, limit, offset)
}

func (p *CRUDSystemLookup) ListCompanies(ctx context.Context, tenantID string, limit, offset int32) ([]map[string]any, int64, error) {
	filters := map[string]any{}
	if tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	return crudListRecords(ctx, p.crud, "Company", "plugincaps.system.list_companies_failed", "plugincaps.CRUDSystemLookup.ListCompanies", filters, limit, offset)
}

var _ SystemLookupPort = (*CRUDSystemLookup)(nil)
