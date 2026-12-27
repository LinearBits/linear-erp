// Package repository holds the raw-SQL persistence for the dashboard module:
// dashboard definitions, widget instances, and the revenue, top-product and
// low-stock queries behind the dashboard figures.
package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/dashboard/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// Repository persists dashboard definitions and widget instances.
type Repository struct {
	pool db.Pool
}

// New returns a Repository over pool.
func New(pool db.Pool) *Repository {
	return &Repository{pool: pool}
}

// ListDashboardTemplates lists dashboard definitions for a tenant, optionally
// filtered by dashboard key and company.
func (r *Repository) ListDashboardTemplates(ctx context.Context, tenantID, companyID, dashboardKey string) ([]types.DashboardTemplateDTO, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	q := `SELECT id, COALESCE(company_id,''), dashboard_key, label, scope, COALESCE(role_id,''), is_default, COALESCE(raw_payload, '{}'::jsonb)
		FROM dashboard_definitions
		WHERE tenant_id = $1 AND (company_id = NULLIF($2,'') OR company_id IS NULL)
			AND deleted_at IS NULL`
	args := []any{tenantID, companyID}
	if dashboardKey != "" {
		q += ` AND dashboard_key = $3`
		args = append(args, dashboardKey)
	}
	q += ` ORDER BY dashboard_key, label, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.DashboardTemplateDTO, error) {
		paged, pageArgs := pagination.AppendLimitOffset(q, args, limit, offset)
		rows, err := postgres.Querier(ctx, r.pool).Query(ctx, paged, pageArgs...)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.list_templates_failed", "dashboard.repository.ListDashboardTemplates", "query", err)
		}
		defer rows.Close()

		var templates []types.DashboardTemplateDTO
		for rows.Next() {
			var t types.DashboardTemplateDTO
			var rawLayout []byte
			if err := rows.Scan(&t.ID, &t.CompanyID, &t.DashboardKey, &t.Label, &t.Scope, &t.RoleID, &t.IsDefault, &rawLayout); err != nil {
				return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.list_templates_scan_failed", "dashboard.repository.ListDashboardTemplates", "scan", err)
			}
			if len(rawLayout) > 0 {
				var layout map[string]any
				if err := json.Unmarshal(rawLayout, &layout); err != nil {
					return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.list_templates_decode_failed", "dashboard.repository.ListDashboardTemplates", "decode_layout", err)
				}
				if len(layout) > 0 {
					t.Layout = layout
				}
			}
			templates = append(templates, t)
		}
		if err := rows.Err(); err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.list_templates_rows_err", "dashboard.repository.ListDashboardTemplates", "rows_err", err)
		}
		return templates, nil
	})
}

// SaveDashboardTemplate upserts a dashboard definition.
func (r *Repository) SaveDashboardTemplate(
	ctx context.Context,
	id, tenantID, companyID, dashboardKey, label, scope, roleID, userID string,
	isDefault bool,
	layoutJSON []byte,
	now time.Time,
) error {
	tag, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		INSERT INTO dashboard_definitions (
			id, tenant_id, company_id, dashboard_key, label, scope, role_id, user_id, is_default, raw_payload, created_by, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),NULLIF($8,''),$9,COALESCE($12::jsonb, '{}'::jsonb),$10,$11,$11)
		ON CONFLICT (id) DO UPDATE SET
			label = EXCLUDED.label,
			scope = EXCLUDED.scope,
			role_id = EXCLUDED.role_id,
			is_default = EXCLUDED.is_default,
			raw_payload = COALESCE($12::jsonb, dashboard_definitions.raw_payload),
			updated_at = EXCLUDED.updated_at
		WHERE dashboard_definitions.tenant_id = EXCLUDED.tenant_id
			AND dashboard_definitions.company_id IS NOT DISTINCT FROM EXCLUDED.company_id
			AND dashboard_definitions.dashboard_key = EXCLUDED.dashboard_key
			AND dashboard_definitions.deleted_at IS NULL`,
		id, tenantID, nullIfEmpty(companyID), dashboardKey, label,
		scope, roleID, userID, isDefault, userID, now, nullIfEmpty(string(layoutJSON)),
	)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.save_template_failed", "dashboard.repository.SaveDashboardTemplate", "exec", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("a dashboard template with this id has a different scope or was deleted")
	}
	return nil
}

// SaveWidgetInstance updates only an active widget with the same owner,
// definition, dashboard key, and widget type.
func (r *Repository) SaveWidgetInstance(
	ctx context.Context,
	id, tenantID, companyID, dashboardDefinitionID, dashboardKey, widgetTypeKey, title string,
	configJSON []byte,
	defaultSize, defaultHeight string,
	isVisibleDefault bool,
	drillJSON []byte,
	userID string,
	now time.Time,
) error {
	tag, err := postgres.Querier(ctx, r.pool).Exec(ctx, `
		INSERT INTO dashboard_widget_instances (
			id, tenant_id, company_id, dashboard_definition_id, dashboard_key,
			widget_type_key, title, config, sort_order, default_size, default_height,
			is_visible_default, drill_down, source, created_by, created_at, updated_at
		) VALUES ($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,0,$9,NULLIF($10,''),$11,$12,'tenant',$13,$14,$14)
		ON CONFLICT (id) DO UPDATE SET
			title = EXCLUDED.title,
			config = EXCLUDED.config,
			default_size = EXCLUDED.default_size,
			default_height = EXCLUDED.default_height,
			is_visible_default = EXCLUDED.is_visible_default,
			drill_down = EXCLUDED.drill_down,
			updated_at = EXCLUDED.updated_at
		WHERE dashboard_widget_instances.tenant_id = EXCLUDED.tenant_id
			AND dashboard_widget_instances.company_id IS NOT DISTINCT FROM EXCLUDED.company_id
			AND dashboard_widget_instances.dashboard_definition_id IS NOT DISTINCT FROM EXCLUDED.dashboard_definition_id
			AND dashboard_widget_instances.dashboard_key = EXCLUDED.dashboard_key
			AND dashboard_widget_instances.widget_type_key = EXCLUDED.widget_type_key
			AND dashboard_widget_instances.deleted_at IS NULL`,
		id, tenantID, nullIfEmpty(companyID), dashboardDefinitionID,
		dashboardKey, widgetTypeKey, title, configJSON,
		defaultSize, defaultHeight, isVisibleDefault, drillJSON, userID, now,
	)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.save_widget_failed", "dashboard.repository.SaveWidgetInstance", "exec", err)
	}
	if tag.RowsAffected() == 0 {
		// ON CONFLICT skipped the UPDATE because the existing row has a
		// different identity or has been deleted.
		return apperr.Conflict("a widget with this id has a different definition or scope, or was deleted")
	}
	return nil
}

// DeleteWidgetInstance soft-deletes a widget instance in the exact tenant and
// company scope. A miss is reported as not found.
func (r *Repository) DeleteWidgetInstance(ctx context.Context, id, tenantID, companyID string) error {
	q := `UPDATE dashboard_widget_instances SET deleted_at = NOW()
		WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
			AND company_id IS NOT DISTINCT FROM NULLIF($3,'')`
	tag, err := postgres.Querier(ctx, r.pool).Exec(ctx, q, id, tenantID, companyID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.delete_widget_failed", "dashboard.repository.DeleteWidgetInstance", "exec", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("WidgetInstance", id)
	}
	return nil
}

// ListWidgetInstances lists tenant-source widget instances, optionally filtered
// by dashboard key and company.
func (r *Repository) ListWidgetInstances(ctx context.Context, tenantID, companyID, dashboardKey string) ([]types.WidgetInstanceDTO, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	q := `
		SELECT id, COALESCE(company_id,''), COALESCE(dashboard_definition_id,''), dashboard_key, widget_type_key, title, config,
			sort_order, COALESCE(default_size,'md'), COALESCE(default_height,''),
			is_visible_default, source, drill_down
		FROM dashboard_widget_instances
		WHERE tenant_id = $1 AND (company_id = NULLIF($2,'') OR company_id IS NULL)
			AND deleted_at IS NULL AND source = 'tenant'`
	args := []any{tenantID, companyID}

	if dashboardKey != "" {
		q += ` AND dashboard_key = $3`
		args = append(args, dashboardKey)
	}
	q += ` ORDER BY dashboard_key, sort_order, created_at, id`
	return pagination.SelectPage(ctx, func(limit, offset int32) ([]types.WidgetInstanceDTO, error) {
		paged, pageArgs := pagination.AppendLimitOffset(q, args, limit, offset)
		rows, err := postgres.Querier(ctx, r.pool).Query(ctx, paged, pageArgs...)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.list_widgets_failed", "dashboard.repository.ListWidgetInstances", "query", err)
		}
		defer rows.Close()
		items, err := scanWidgetInstanceRows(rows)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.list_widgets_scan_failed", "dashboard.repository.ListWidgetInstances", "scan", err)
		}
		return items, nil
	})
}

// ResolveDashboardForUser resolves the widget instances for a dashboard key:
// the tenant's own widgets and the ones bound to any of roleIDs (the caller's
// roles).
func (r *Repository) ResolveDashboardForUser(ctx context.Context, tenantID, companyID, dashboardKey string, roleIDs []string) ([]types.WidgetInstanceDTO, error) {
	ctx = postgres.ReadQueryCtx(ctx, r.pool)
	q := `
		SELECT id, COALESCE(company_id,''), COALESCE(dashboard_definition_id,''), dashboard_key, widget_type_key, title, config,
			sort_order, COALESCE(default_size,'md'), COALESCE(default_height,''),
			is_visible_default, source, drill_down
		FROM dashboard_widget_instances
		WHERE tenant_id = $1 AND dashboard_key = $2
			AND (company_id = NULLIF($3,'') OR company_id IS NULL)
			AND deleted_at IS NULL
			AND is_visible_default = TRUE
			AND (source = 'tenant' OR id IN (
				SELECT wi.id FROM dashboard_widget_instances wi
				JOIN dashboard_definitions dd ON dd.id = wi.dashboard_definition_id
				WHERE dd.role_id = ANY($4::text[]) AND dd.deleted_at IS NULL AND wi.deleted_at IS NULL
			))
		ORDER BY sort_order, created_at, id`
	args := []any{tenantID, dashboardKey, companyID, roleIDs}
	return pagination.ScanCapped(0, func(limit, offset int32) ([]types.WidgetInstanceDTO, error) {
		paged, pageArgs := pagination.AppendLimitOffset(q, args, limit, offset)
		rows, err := postgres.Querier(ctx, r.pool).Query(ctx, paged, pageArgs...)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.resolve_failed", "dashboard.repository.ResolveDashboardForUser", "query", err)
		}
		defer rows.Close()
		items, err := scanWidgetInstanceRows(rows)
		if err != nil {
			return nil, logging.LogInfraErrorAndReturn(ctx, "dashboard.repo.resolve_scan_failed", "dashboard.repository.ResolveDashboardForUser", "scan", err)
		}
		return items, nil
	})
}

func nullIfEmpty(s string) any {
	return conv.NullIfEmpty(s)
}

func scanWidgetInstanceRows(rows pgx.Rows) ([]types.WidgetInstanceDTO, error) {
	var instances []types.WidgetInstanceDTO
	for rows.Next() {
		var inst types.WidgetInstanceDTO
		var configRaw, drillRaw []byte
		if err := rows.Scan(
			&inst.ID, &inst.CompanyID, &inst.DashboardDefinitionID, &inst.DashboardKey, &inst.WidgetTypeKey, &inst.Title,
			&configRaw, &inst.SortOrder,
			&inst.DefaultSize, &inst.DefaultHeight, &inst.IsVisibleDefault,
			&inst.Source, &drillRaw,
		); err != nil {
			return nil, err
		}
		if len(configRaw) > 0 {
			if err := json.Unmarshal(configRaw, &inst.Config); err != nil {
				return nil, fmt.Errorf("widget %s config: %w", inst.ID, err)
			}
		}
		if len(drillRaw) > 0 {
			if err := json.Unmarshal(drillRaw, &inst.DrillDown); err != nil {
				return nil, fmt.Errorf("widget %s drill-down: %w", inst.ID, err)
			}
		}
		instances = append(instances, inst)
	}
	return instances, rows.Err()
}
