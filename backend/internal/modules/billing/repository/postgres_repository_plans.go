package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const planColumns = `code, name, description, currency, price_monthly_cents, price_yearly_cents,
	COALESCE(stripe_price_monthly, ''), COALESCE(stripe_price_yearly, ''), included_modules, is_active, display_order,
	people_limit, company_limit, till_limit`

func scanPlan(row pgx.Row) (types.Plan, error) {
	var p types.Plan
	var modules []byte
	err := row.Scan(&p.Code, &p.Name, &p.Description, &p.Currency, &p.PriceMonthlyCents, &p.PriceYearlyCents,
		&p.StripePriceMonthly, &p.StripePriceYearly, &modules, &p.IsActive, &p.DisplayOrder,
		&p.PeopleLimit, &p.CompanyLimit, &p.TillLimit)
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(modules, &p.IncludedModules); err != nil {
		return p, err
	}
	return p, nil
}

// ListPlans returns the platform plan catalog in display order.
func (r *Repository) ListPlans(ctx context.Context, activeOnly bool) ([]types.Plan, error) {
	ctx = r.ReadCtx(ctx)
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT `+planColumns+` FROM platform_plans
		 WHERE is_active OR NOT $1
		 ORDER BY display_order, code`, activeOnly)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.list_plans_failed", "billing.repository.ListPlans", "query", err)
	}
	plans, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.Plan, error) { return scanPlan(row) })
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.list_plans_failed", "billing.repository.ListPlans", "scan", err)
	}
	return plans, nil
}

// GetPlan returns one plan, or nil.
func (r *Repository) GetPlan(ctx context.Context, code string) (*types.Plan, error) {
	ctx = r.ReadCtx(ctx)
	p, err := scanPlan(r.Querier(ctx).QueryRow(ctx, `SELECT `+planColumns+` FROM platform_plans WHERE code = $1`, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.get_plan_failed", "billing.repository.GetPlan", "query", err)
	}
	return &p, nil
}

// InsertPlan stores a new plan and reports whether it was stored: false means
// the code is already in the catalog (also when another operator created it a
// moment ago), and that plan is left as it is.
func (r *Repository) InsertPlan(ctx context.Context, p types.Plan) (bool, error) {
	modules, err := json.Marshal(p.IncludedModules)
	if err != nil {
		return false, err
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO platform_plans (
		  code, name, description, currency, price_monthly_cents, price_yearly_cents,
		  stripe_price_monthly, stripe_price_yearly, included_modules, is_active, display_order,
		  people_limit, company_limit, till_limit
		)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9::jsonb, $10, $11, $12, $13, $14)
		ON CONFLICT (code) DO NOTHING`,
		p.Code, p.Name, p.Description, p.Currency, p.PriceMonthlyCents, p.PriceYearlyCents,
		p.StripePriceMonthly, p.StripePriceYearly, modules, p.IsActive, p.DisplayOrder,
		p.PeopleLimit, p.CompanyLimit, p.TillLimit,
	)
	if err != nil {
		return false, logging.LogInfraErrorAndReturn(ctx, "billing.repo.insert_plan_failed", "billing.repository.InsertPlan", "exec", err)
	}
	return tag.RowsAffected() == 1, nil
}

// UpdatePlan replaces the plan with p's code and reports whether it exists.
// It never creates one: a mistyped code must not add a plan to the catalog.
func (r *Repository) UpdatePlan(ctx context.Context, p types.Plan) (bool, error) {
	modules, err := json.Marshal(p.IncludedModules)
	if err != nil {
		return false, err
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE platform_plans SET
		  name = $2,
		  description = $3,
		  currency = $4,
		  price_monthly_cents = $5,
		  price_yearly_cents = $6,
		  stripe_price_monthly = NULLIF($7, ''),
		  stripe_price_yearly = NULLIF($8, ''),
		  included_modules = $9::jsonb,
		  is_active = $10,
		  display_order = $11,
		  people_limit = $12,
		  company_limit = $13,
		  till_limit = $14,
		  updated_at = NOW()
		WHERE code = $1`,
		p.Code, p.Name, p.Description, p.Currency, p.PriceMonthlyCents, p.PriceYearlyCents,
		p.StripePriceMonthly, p.StripePriceYearly, modules, p.IsActive, p.DisplayOrder,
		p.PeopleLimit, p.CompanyLimit, p.TillLimit,
	)
	if err != nil {
		return false, logging.LogInfraErrorAndReturn(ctx, "billing.repo.update_plan_failed", "billing.repository.UpdatePlan", "exec", err)
	}
	return tag.RowsAffected() == 1, nil
}

// SyncTenantPlan copies the tenant's newest subscription onto the tenant:
// subscription_status always, subscription_plan when the subscription names a
// plan. While the subscription is active or trialing the plan's modules are
// enabled, and a plan change (a downgrade in the portal) suspends the modules
// only the previous plan included; a canceled, unpaid, past_due, or
// incomplete_expired subscription disables the plan's optional modules (core
// shop apps stay on). The tenant row is written last, so a sync that fails
// midway still sees the previous plan when Stripe redelivers the event.
func (r *Repository) SyncTenantPlan(ctx context.Context, tenantID string) error {
	q := r.Querier(ctx)
	var planCode, status string
	err := q.QueryRow(ctx, `
		SELECT COALESCE(plan_code, ''), status FROM stripe_subscriptions
		 WHERE tenant_id = $1 AND deleted_at IS NULL
		 ORDER BY CASE WHEN status IN ('active','trialing','past_due') THEN 0
		               WHEN status IN ('unpaid','paused') THEN 1
		               ELSE 2 END,
		          created_at DESC, id DESC LIMIT 1`, tenantID,
	).Scan(&planCode, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.sync_plan_failed", "billing.repository.SyncTenantPlan", "read_subscription", err)
	}
	var previousPlan string
	err = q.QueryRow(ctx, `SELECT COALESCE(subscription_plan, '') FROM tenants WHERE id = $1`, tenantID).Scan(&previousPlan)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.sync_plan_failed", "billing.repository.SyncTenantPlan", "read_tenant", err)
	}
	if err := r.syncPlanModules(ctx, tenantID, previousPlan, planCode, status); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		UPDATE tenants
		   SET subscription_status = $2,
		       subscription_plan = COALESCE(NULLIF($3, ''), subscription_plan),
		       updated_at = NOW()
		 WHERE id = $1`, tenantID, status, planCode); err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "billing.repo.sync_plan_failed", "billing.repository.SyncTenantPlan", "update_tenant", err)
	}
	return nil
}

// syncPlanModules switches the tenant's modules to match a subscription on
// planCode in status, coming from previousPlan.
func (r *Repository) syncPlanModules(ctx context.Context, tenantID, previousPlan, planCode, status string) error {
	q := r.Querier(ctx)
	if planCode == "" {
		return nil
	}
	if status == "active" || status == "trialing" {
		// Suspend the previous plan's modules first; the restore below turns
		// back on the ones the new plan also includes.
		previous := strings.ToLower(strings.TrimSpace(previousPlan))
		if previous != "" && previous != strings.ToLower(strings.TrimSpace(planCode)) {
			if err := entitlements.DisableLapsedPlanModules(ctx, q, tenantID, previous); err != nil {
				return logging.LogInfraErrorAndReturn(ctx, "billing.repo.sync_plan_failed", "billing.repository.SyncTenantPlan", "disable_previous_plan", err)
			}
		}
		if err := entitlements.ApplyPlanModules(ctx, q, tenantID, planCode, ""); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "billing.repo.sync_plan_failed", "billing.repository.SyncTenantPlan", "apply_modules", err)
		}
		// ApplyPlanModules only adds missing modules: switch on the plan's
		// modules a lapse suspended, and the optional apps a new shop is seeded
		// with switched off (tenant-wide, still 'active'). A module switched off
		// by hand is 'cancelled' and stays off. A plan taken off sale still
		// serves the subscribers on it, so a paid lapse is restored on it too.
		if _, err := q.Exec(ctx, `
			UPDATE tenant_modules tm
			   SET enabled = true, status = 'active', updated_at = NOW()
			  FROM platform_plans p
			 WHERE p.code = $2
			   AND tm.tenant_id = $1 AND tm.deleted_at IS NULL
			   AND NOT tm.enabled
			   AND (tm.status = 'suspended' OR (tm.status = 'active' AND tm.company_id IS NULL))
			   AND tm.module_code IN (SELECT jsonb_array_elements_text(p.included_modules))`,
			tenantID, strings.ToLower(strings.TrimSpace(planCode))); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "billing.repo.sync_plan_failed", "billing.repository.SyncTenantPlan", "restore_modules", err)
		}
		return nil
	}
	if entitlements.LapsedPlanStatus(status) {
		if err := entitlements.DisableLapsedPlanModules(ctx, q, tenantID, planCode); err != nil {
			return logging.LogInfraErrorAndReturn(ctx, "billing.repo.sync_plan_failed", "billing.repository.SyncTenantPlan", "disable_modules", err)
		}
	}
	return nil
}

// UnknownModuleCodes returns the codes that name no live module.
func (r *Repository) UnknownModuleCodes(ctx context.Context, codes []string) ([]string, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	ctx = r.ReadCtx(ctx)
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT c FROM unnest($1::text[]) AS c
		 WHERE NOT EXISTS (SELECT 1 FROM modules m WHERE m.code = c AND m.deleted_at IS NULL)
		 ORDER BY c`, codes)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "billing.repo.unknown_modules_failed", "billing.repository.UnknownModuleCodes", "query", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// TenantName returns the tenant's display name.
func (r *Repository) TenantName(ctx context.Context, tenantID string) (string, error) {
	ctx = r.ReadCtx(ctx)
	var name string
	err := r.Querier(ctx).QueryRow(ctx,
		`SELECT COALESCE(name, '') FROM tenants WHERE id = $1 AND deleted_at IS NULL`, tenantID,
	).Scan(&name)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "billing.repo.tenant_name_failed", "billing.repository.TenantName", "query", err)
	}
	return name, nil
}
