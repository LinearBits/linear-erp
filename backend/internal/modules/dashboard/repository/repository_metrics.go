package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// AssignDashboardToRole upserts a role-scoped dashboard definition, optionally
// clearing the previous default for the same tenant/key/role, in a single
// transaction.
func (r *Repository) AssignDashboardToRole(
	ctx context.Context,
	id, tenantID, companyID, dashboardKey, label, roleID, userID string,
	isDefault bool,
	layoutJSON []byte,
	now time.Time,
) error {
	// RunInTx joins an ambient RLS tx when present; a raw pool.Begin nested on
	// the RLS pool errors non-retryably.
	return postgres.RunInTx(ctx, r.pool, func(tx pgx.Tx) error {
		if isDefault {
			if _, err := tx.Exec(ctx, `
			UPDATE dashboard_definitions SET is_default = FALSE, updated_at = $1
			WHERE tenant_id = $2 AND company_id IS NOT DISTINCT FROM NULLIF($3,'')
				AND dashboard_key = $4 AND role_id = $5 AND deleted_at IS NULL`,
				now, tenantID, companyID, dashboardKey, roleID,
			); err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.clear_role_defaults_failed", "dashboard.repository.AssignDashboardToRole", "clear_defaults", err)
			}
		}

		// A new template without a label is named after the role; an existing
		// one keeps its label unless the caller names a new one.
		newLabel := label
		if newLabel == "" {
			newLabel = fmt.Sprintf("Role dashboard (%s)", roleID)
		}
		tag, err := tx.Exec(ctx, `
		INSERT INTO dashboard_definitions (
			id, tenant_id, company_id, dashboard_key, label, scope, role_id, is_default, raw_payload, created_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,'role',$6,$7,COALESCE($11::jsonb, '{}'::jsonb),$8,$9,$9)
		ON CONFLICT (id) DO UPDATE SET
			label = COALESCE(NULLIF($10, ''), dashboard_definitions.label),
			scope = 'role',
			role_id = EXCLUDED.role_id,
			is_default = EXCLUDED.is_default,
			raw_payload = COALESCE($11::jsonb, dashboard_definitions.raw_payload),
			updated_at = EXCLUDED.updated_at
		WHERE dashboard_definitions.tenant_id = EXCLUDED.tenant_id
			AND dashboard_definitions.company_id IS NOT DISTINCT FROM EXCLUDED.company_id
			AND dashboard_definitions.dashboard_key = EXCLUDED.dashboard_key
			AND dashboard_definitions.deleted_at IS NULL`,
			id, tenantID, nullIfEmpty(companyID), dashboardKey, newLabel,
			roleID, isDefault, userID, now, label, nullIfEmpty(string(layoutJSON)),
		)
		if err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.assign_role_failed", "dashboard.repository.AssignDashboardToRole", "upsert", err)
		}
		if tag.RowsAffected() == 0 {
			return apperr.Conflict("a dashboard template with this id has a different scope or was deleted")
		}
		return nil
	})
}

// RowScope is a caller's row data scope beyond tenant and company, as column
// equality predicates (e.g. created_by for "own records" roles). Empty means
// every company row. The module owning the rows applies it in its own SQL.
type RowScope = plugincaps.RowScope

// ErrUnsupportedRowScope reports a row scope that cannot be expressed as SQL
// column predicates; callers fall back to the scoped entity path.
var ErrUnsupportedRowScope = plugincaps.ErrUnsupportedRowScope
