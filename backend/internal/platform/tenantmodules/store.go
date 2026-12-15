// Package tenantmodules reads plugin enablement from tenant_modules.
// The app composition root and the toggle transaction both call it so the SQL
// stays in one repository.
package tenantmodules

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

func logFailure(ctx context.Context, event, step, tenantID string, err error) error {
	logging.InfraEvent(
		ctx, slog.LevelError, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "tenantmodules.Enabled"),
		slog.String(logging.FieldFailureStep, step),
		slog.String("tenant_id", tenantID),
	)
	return err
}

// Enabled returns the tenant-wide plugin enablement map.
func Enabled(ctx context.Context, q db.DBTX, tenantID string) (map[string]bool, error) {
	const query = `SELECT COALESCE(linked.code, current_by_code.code),
	                    tm.enabled AND COALESCE(tm.status, 'active') = 'active'
 AND (tm.subscription_type IS DISTINCT FROM 'trial' OR tm.trial_ends_at IS NULL OR tm.trial_ends_at > NOW()),
	                    tm.company_id IS NULL AS tenant_wide
	             FROM tenant_modules tm
	             LEFT JOIN modules linked
	               ON linked.id = tm.module_id AND linked.deleted_at IS NULL
	             LEFT JOIN modules current_by_code
	               ON linked.id IS NULL
	              AND current_by_code.code = tm.module_code
	              AND current_by_code.deleted_at IS NULL
	            WHERE tm.tenant_id = $1
	              AND COALESCE(linked.code, current_by_code.code) IS NOT NULL
	              AND COALESCE(linked.code, current_by_code.code) <> ''
	              AND tm.deleted_at IS NULL
 AND tm.company_id IS NULL`
	rows, err := q.Query(ctx, query, tenantID)
	if err != nil {
		return nil, logFailure(ctx, "server.plugins.query_enabled_failed", "query", tenantID, err)
	}
	if rows == nil {
		return map[string]bool{}, nil
	}
	defer rows.Close()
	out := make(map[string]bool)
	tenantWide := make(map[string]bool)
	for rows.Next() {
		var (
			code     string
			enabled  bool
			isTenant bool
		)
		if err := rows.Scan(&code, &enabled, &isTenant); err != nil {
			return nil, logFailure(ctx, "server.plugins.query_enabled_scan_failed", "scan", tenantID, err)
		}
		pluginID := pluginkit.PluginIDForModuleCode(code)
		if isTenant {
			v, seen := tenantWide[pluginID]
			tenantWide[pluginID] = (seen && v) || enabled
			continue
		}
		if _, hasTenantWide := tenantWide[pluginID]; !hasTenantWide {
			out[pluginID] = out[pluginID] || enabled
		}
	}
	if err := rows.Err(); err != nil {
		return nil, logFailure(ctx, "server.plugins.query_enabled_rows_err", "rows_err", tenantID, err)
	}
	for pluginID, enabled := range tenantWide {
		out[pluginID] = enabled
	}
	return out, nil
}

// CompanyEnabled returns company-scoped plugin overrides. An empty companyID
// yields no overrides.
func CompanyEnabled(ctx context.Context, q db.DBTX, tenantID, companyID string) (map[string]bool, error) {
	if companyID == "" {
		return nil, nil
	}
	rows, err := q.Query(ctx, `SELECT DISTINCT ON (m.code) m.code,
 tm.enabled AND COALESCE(tm.status, 'active') = 'active'
 AND (tm.subscription_type IS DISTINCT FROM 'trial' OR tm.trial_ends_at IS NULL OR tm.trial_ends_at > NOW())
 FROM tenant_modules tm JOIN modules m ON m.id = tm.module_id
 WHERE tm.tenant_id = $1 AND tm.company_id = $2
 AND tm.deleted_at IS NULL AND m.deleted_at IS NULL
 ORDER BY m.code, tm.updated_at DESC NULLS LAST, tm.created_at DESC, tm.id DESC`, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		return map[string]bool{}, nil
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var code string
		var enabled bool
		if err := rows.Scan(&code, &enabled); err != nil {
			return nil, err
		}
		out[pluginkit.PluginIDForModuleCode(code)] = enabled
	}
	return out, rows.Err()
}
