package spec

import "context"

// FilterEntityRows applies tenant/company scope specs to generic entity list rows.
func FilterEntityRows(ctx context.Context, rows []map[string]any, tenantID, companyID string) []map[string]any {
	spec := TenantScope[map[string]any](tenantID).And(CompanyScope[map[string]any](companyID))
	return Filter(ctx, rows, spec)
}
