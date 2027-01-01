// Package entitlements turns a tenant's platform plan into enabled modules.
package entitlements

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// ApplyPlanModules enables, tenant-wide, every module the platform plan
// includes. It only adds: a module the tenant already has keeps its state, and
// an unknown or inactive plan changes nothing. planCode "" uses the tenant's
// current plan.
func ApplyPlanModules(ctx context.Context, q db.DBTX, tenantID, planCode, createdBy string) error {
	if strings.TrimSpace(tenantID) == "" {
		return errors.New("apply plan modules: tenant_id is required")
	}
	planCode = strings.ToLower(strings.TrimSpace(planCode))
	if planCode == "" {
		if err := q.QueryRow(ctx,
			`SELECT COALESCE(subscription_plan, '') FROM tenants WHERE id = $1 AND deleted_at IS NULL`,
			tenantID,
		).Scan(&planCode); err != nil {
			return fmt.Errorf("resolve tenant plan: %w", err)
		}
		if planCode == "" {
			return nil
		}
	}
	// The trial plan lists every optional module as eligible to activate via
	// Settings -> Apps (PlanIncludes/PlanModules) rather than turning all of
	// them on automatically at provisioning time; starter modules are chosen by
	// industry preset or explicit onboarding selection instead.
	if planCode == "trial" {
		return nil
	}

	var raw []byte
	err := q.QueryRow(ctx,
		`SELECT included_modules FROM platform_plans WHERE code = $1 AND is_active`, planCode,
	).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load plan %q: %w", planCode, err)
	}
	var modules []string
	if err := json.Unmarshal(raw, &modules); err != nil {
		return fmt.Errorf("parse plan %q modules: %w", planCode, err)
	}
	if len(modules) == 0 {
		return nil
	}
	_, err = q.Exec(ctx, `
		INSERT INTO tenant_modules (
			id, tenant_id, company_id, module_id, module_code,
			enabled, status, subscription_type, activated_date,
			created_by_id, created_at, updated_at, raw_payload
		)
		SELECT gen_random_uuid()::text, $1, NULL, m.id, m.code,
		       true, 'active', 'included', NOW(),
		       NULLIF($2, ''), NOW(), NOW(), '{}'
		  FROM modules m
		 WHERE m.deleted_at IS NULL
		   AND COALESCE(m.is_active, true)
		   AND m.code = ANY($3::text[])
		   AND NOT EXISTS (
		     SELECT 1 FROM tenant_modules tm
		      WHERE tm.tenant_id = $1 AND tm.module_id = m.id
		        AND tm.company_id IS NULL AND tm.deleted_at IS NULL)`,
		tenantID, createdBy, modules)
	if err != nil {
		return fmt.Errorf("enable plan %q modules: %w", planCode, err)
	}
	return nil
}

// PlanIncludes reports whether the tenant's current, active platform plan
// includes the module.
func PlanIncludes(ctx context.Context, q db.DBTX, tenantID, moduleCode string) (bool, error) {
	modules, err := PlanModules(ctx, q, tenantID)
	if err != nil {
		return false, err
	}
	_, ok := modules[strings.ToLower(strings.TrimSpace(moduleCode))]
	return ok, nil
}

// PlanModules returns the module codes of the tenant's current, active
// platform plan; none when the tenant has no such plan.
func PlanModules(ctx context.Context, q db.DBTX, tenantID string) (map[string]struct{}, error) {
	out := map[string]struct{}{}
	if strings.TrimSpace(tenantID) == "" {
		return out, nil
	}
	var raw []byte
	err := q.QueryRow(ctx, `
		SELECT p.included_modules
		  FROM tenants t
		  JOIN platform_plans p ON p.code = lower(btrim(t.subscription_plan)) AND p.is_active
		 WHERE t.id = $1 AND t.deleted_at IS NULL`, tenantID).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load tenant plan modules: %w", err)
	}
	var modules []string
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &modules); err != nil {
		return nil, fmt.Errorf("parse tenant plan modules: %w", err)
	}
	for _, code := range modules {
		out[strings.ToLower(strings.TrimSpace(code))] = struct{}{}
	}
	return out, nil
}

// alwaysOnModuleCodes stay enabled when a subscription lapses so the shop can
// sell, recover billing, reach settings, and preserve platform/default-on providers.
var alwaysOnModuleCodes = []string{
	"pos", "inventory", "sales", "customers", "returns",
	"finance", "accounting", "tax", "purchasing", "receiving", "workflow",
	"auth", "catalog", "billing", "pos_session", "vendors", "invitations",
	"dashboard", "core_dashboard", "coderevision",
	"settings", "onboarding", "core", "hr", "reports",
	"payroll", "collaboration", "knowledge",
	"ai", "apikeys", "edge_functions", "export", "observability",
	"platformadmin", "system", "templates", "webhooks", "attachments",
}

func LapsedPlanStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "canceled", "cancelled", "suspended", "expired", "unpaid", "past_due", "incomplete_expired":
		return true
	}
	return false
}

// DisableLapsedPlanModules turns off the plan's optional modules for the
// tenant. Essential shop apps, providers, and billing stay enabled.
func DisableLapsedPlanModules(ctx context.Context, q db.DBTX, tenantID, planCode string) error {
	if strings.TrimSpace(tenantID) == "" {
		return errors.New("disable lapsed plan modules: tenant_id is required")
	}
	planCode = strings.ToLower(strings.TrimSpace(planCode))
	if planCode == "" {
		return nil
	}
	// A retired plan's subscribers still hold its modules until they lapse:
	// read the plan whether or not it is still on sale.
	var raw []byte
	err := q.QueryRow(ctx,
		`SELECT included_modules FROM platform_plans WHERE code = $1`, planCode,
	).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load plan %q: %w", planCode, err)
	}
	var modules []string
	if err := json.Unmarshal(raw, &modules); err != nil {
		return fmt.Errorf("parse plan %q modules: %w", planCode, err)
	}
	if len(modules) == 0 {
		return nil
	}
	_, err = q.Exec(ctx, `
		UPDATE tenant_modules tm
		   SET enabled = false, status = 'suspended', updated_at = NOW()
		 WHERE tm.tenant_id = $1
		   AND tm.deleted_at IS NULL
		   AND tm.enabled
		   AND tm.module_code = ANY($2::text[])
		   AND NOT (tm.module_code = ANY($3::text[]))`,
		tenantID, modules, alwaysOnModuleCodes)
	if err != nil {
		return fmt.Errorf("disable plan %q modules: %w", planCode, err)
	}
	return nil
}
