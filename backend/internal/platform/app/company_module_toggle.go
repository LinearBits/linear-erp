package app

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func (h *pluginsHandler) toggleCompanyModule(ctx context.Context, tx pgx.Tx, tenantID, companyID, moduleID, pluginID string, manifest pluginkit.Manifest, desired *bool) (bool, bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM companies WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL)`, companyID, tenantID).Scan(&exists); err != nil {
		return false, false, err
	}
	if !exists {
		return false, false, apperr.Forbidden("company does not belong to the active tenant")
	}
	stored, err := queryEnabledPlugins(ctx, tx, tenantID)
	if err != nil {
		return false, false, err
	}
	overrides, err := queryCompanyEnabledPlugins(ctx, tx, tenantID, companyID)
	if err != nil {
		return false, false, err
	}
	for id, enabled := range overrides {
		stored[id] = enabled
	}
	old := pluginkit.ShopModuleEnabledByDefault(manifest)
	if value, ok := stored[pluginID]; ok {
		old = value
	}
	enabled := !old
	if desired != nil {
		enabled = *desired
	}
	if err := h.checkEnableAllowed(ctx, tx, manifest, enabled); err != nil {
		return false, false, err
	}
	if err := h.host.ValidateCompanyModules(stored, pluginID, enabled); err != nil {
		return false, false, &toggleConflictError{err: err}
	}
	status, subscriptionType := tenantModuleToggleMeta(enabled)
	moduleCode := pluginkit.ModuleCodeFor(pluginID)
	result, err := tx.Exec(ctx, `UPDATE tenant_modules SET enabled = $1, status = $2,
 module_code = COALESCE(NULLIF(module_code, ''), $7),
 subscription_type = CASE WHEN $1 THEN $3 ELSE subscription_type END, updated_at = NOW()
 WHERE tenant_id = $4 AND company_id = $5 AND module_id = $6 AND deleted_at IS NULL`, enabled, status, subscriptionType, tenantID, companyID, moduleID, moduleCode)
	if err != nil {
		return false, false, err
	}
	if result.RowsAffected() == 0 {
		_, err = tx.Exec(ctx, `INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, subscription_type, raw_payload)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'{}')`, uuid.NewString(), tenantID, companyID, moduleID, moduleCode, enabled, status, subscriptionType)
		if err != nil {
			return false, false, err
		}
	}
	return enabled, old != enabled, nil
}
