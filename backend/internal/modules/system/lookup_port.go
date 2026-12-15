package system

import (
	"context"

	systemrepo "github.com/LinearBits/linear-erp/internal/modules/system/repository"
	systemtypes "github.com/LinearBits/linear-erp/internal/modules/system/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type systemLookupPort struct {
	repo systemrepo.SystemRepository
}

func NewSystemLookupPort(repo systemrepo.SystemRepository) plugincaps.SystemLookupPort {
	return &systemLookupPort{repo: repo}
}

func (p *systemLookupPort) GetCompany(ctx context.Context, tenantID, companyID string) (map[string]any, error) {
	c, err := p.repo.Companies().GetByID(ctx, tenantID, companyID, companyID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":         c.ID,
		"tenant_id":  c.TenantID,
		"name":       c.Name,
		"currency":   c.Currency,
		"is_active":  c.IsActive,
		"created_at": c.CreatedAt,
		"updated_at": c.UpdatedAt,
	}, nil
}

func (p *systemLookupPort) GetTenant(ctx context.Context, tenantID string) (map[string]any, error) {
	t, err := p.repo.Tenants().GetByID(ctx, tenantID, "", tenantID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":         t.ID,
		"name":       t.Name,
		"is_active":  t.IsActive,
		"host":       t.Host,
		"created_at": t.CreatedAt,
		"updated_at": t.UpdatedAt,
	}, nil
}

func (p *systemLookupPort) GetTenantByHosts(ctx context.Context, hosts []string) (map[string]any, error) {
	t, err := p.repo.GetTenantByHosts(ctx, hosts)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, nil
	}
	return map[string]any{
		"id":         t.ID,
		"name":       t.Name,
		"is_active":  t.IsActive,
		"host":       t.Host,
		"created_at": t.CreatedAt,
		"updated_at": t.UpdatedAt,
	}, nil
}

func (p *systemLookupPort) ListTenants(ctx context.Context, limit, offset int32) ([]map[string]any, int64, error) {
	if limit <= 0 {
		limit = 200
	}
	page := offset/limit + 1
	result, err := p.repo.Tenants().List(ctx, "", "", store.QueryOptions{
		Pagination: store.Pagination{Page: page, Size: limit},
	})
	if err != nil {
		return nil, 0, err
	}
	return tenantsToMaps(result.Items), result.Total, nil
}

func (p *systemLookupPort) ListCompanies(ctx context.Context, tenantID string, limit, offset int32) ([]map[string]any, int64, error) {
	if limit <= 0 {
		limit = 200
	}
	page := offset/limit + 1
	result, err := p.repo.Companies().List(ctx, tenantID, "", store.QueryOptions{
		Pagination: store.Pagination{Page: page, Size: limit},
	})
	if err != nil {
		return nil, 0, err
	}
	return companiesToMaps(result.Items), result.Total, nil
}

func tenantsToMaps(items []systemtypes.Tenant) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, t := range items {
		out = append(out, map[string]any{
			"id":         t.ID,
			"name":       t.Name,
			"is_active":  t.IsActive,
			"host":       t.Host,
			"created_at": t.CreatedAt,
			"updated_at": t.UpdatedAt,
		})
	}
	return out
}

func companiesToMaps(items []systemtypes.Company) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, c := range items {
		out = append(out, map[string]any{
			"id":        c.ID,
			"tenant_id": c.TenantID,
			"name":      c.Name,
			// A platform operator's company list is built from these rows;
			// without them it showed derived codes, no timezone, and archived
			// companies as live ones.
			"code":       c.Code,
			"timezone":   c.Timezone,
			"archived":   c.Archived,
			"currency":   c.Currency,
			"is_active":  c.IsActive,
			"created_at": c.CreatedAt,
			"updated_at": c.UpdatedAt,
		})
	}
	return out
}

var _ plugincaps.SystemLookupPort = (*systemLookupPort)(nil)
