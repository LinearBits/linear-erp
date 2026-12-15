// Package tenantsettings reads tenant_settings rows (workflow approval gate)
// and tenant SSO configuration.
package tenantsettings

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// IsApprovalGateEnabled reports whether the tenant has enabled the workflow
// revision approval gate (GAP-159). A tenant without a settings row has not. A
// failed read is returned as an error: the caller decides, and must not read
// it as "gate off".
func IsApprovalGateEnabled(ctx context.Context, pool db.Pool, tenantID string) (bool, error) {
	if pool == nil || tenantID == "" {
		return false, nil
	}
	var enabled bool
	err := pool.QueryRow(ctx,
		`SELECT approval_gate_enabled FROM tenant_settings WHERE tenant_id = $1`, tenantID,
	).Scan(&enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		logging.L(ctx).Warn("failed to fetch tenant settings for approval gate",
			slog.String("tenant_id", tenantID),
			slog.Any("error", err),
		)
		return false, err
	}
	return enabled, nil
}

// SetApprovalGateEnabled turns the tenant's workflow revision approval gate on
// or off: with it on, a logic publish waits for a second approver.
func SetApprovalGateEnabled(ctx context.Context, pool db.Pool, tenantID string, enabled bool) error {
	if pool == nil || tenantID == "" {
		return errors.New("tenant settings: a tenant is required")
	}
	_, err := pool.Exec(ctx,
		`INSERT INTO tenant_settings (tenant_id, approval_gate_enabled, updated_at)
		 VALUES ($1, $2, now())
		 ON CONFLICT (tenant_id) DO UPDATE
		 SET approval_gate_enabled = EXCLUDED.approval_gate_enabled, updated_at = now()`,
		tenantID, enabled,
	)
	return err
}
