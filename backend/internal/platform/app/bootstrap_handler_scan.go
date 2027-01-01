package app

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// mergeCompanyEnablementOverrides keeps tenant-wide entitlement and applies
// company rows on top. A missing company row inherits the tenant map instead
// of treating the company catalogue as empty.
func mergeCompanyEnablementOverrides(tenantEnabled, companyOverrides map[string]bool) map[string]bool {
	if len(companyOverrides) == 0 {
		return tenantEnabled
	}
	merged := make(map[string]bool, len(tenantEnabled)+len(companyOverrides))
	for id, on := range tenantEnabled {
		merged[id] = on
	}
	for id, on := range companyOverrides {
		merged[id] = on
	}
	return merged
}

func resolvePluginEnabled(m pluginkit.Manifest, enabled map[string]bool) bool {
	return resolvePluginEnabledForTenant(m, enabled, false)
}

func resolvePluginEnabledForTenant(m pluginkit.Manifest, enabled map[string]bool, isSystem bool) bool {
	if pluginkit.IsEssentialShopModule(m) || pluginkit.IsShopProvider(m) {
		return true
	}
	if len(enabled) > 0 {
		if v, present := enabled[m.ID]; present {
			return v
		}
	}
	if isSystem {
		return true
	}
	return pluginkit.ShopModuleEnabledByDefault(m)
}

func scanJSONRows(ctx context.Context, failureLocation, failureStep string, rows pgx.Rows) ([]map[string]any, error) {
	var out []map[string]any
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelError, "server.boot.bootstrap_rows_scan_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, failureLocation),
				slog.String(logging.FieldFailureStep, failureStep),
			)
			return nil, err
		}
		var row map[string]any
		if err := json.Unmarshal(raw, &row); err != nil {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "server.boot.bootstrap_rows_decode_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, failureLocation),
				slog.String(logging.FieldFailureStep, failureStep),
			)
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelError, "server.boot.bootstrap_rows_err",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, failureLocation),
			slog.String(logging.FieldFailureStep, failureStep),
		)
		return nil, err
	}
	return out, nil
}
