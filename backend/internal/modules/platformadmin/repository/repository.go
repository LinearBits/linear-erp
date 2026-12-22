// Package repository owns the platform-admin data access behind the curated
// platform-admin functions.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"runtime"
	"time"

	"github.com/jackc/pgx/v5"

	appdb "github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// Repository provides platform-admin read queries against the application DB.
type Repository struct {
	db appdb.DBTX
}

// NewRepository creates a platform-admin repository over a DBTX.
func NewRepository(db appdb.DBTX) *Repository {
	return &Repository{db: db}
}

// AuditLogs returns audit events newest first: of one tenant or all, of the
// named actions or all, from since on, and after the cursor (before, beforeID:
// the created_at and id of the last row already read) when one is given.
func (r *Repository) AuditLogs(ctx context.Context, tenantID string, actions []string, since, before *time.Time, beforeID string, limit int) ([]map[string]any, error) {
	ctx = appdb.WithReadOnly(ctx)
	var tenantFilter any
	if tenantID != "" {
		tenantFilter = tenantID
	}
	rows, err := r.db.Query(ctx, `
		SELECT to_jsonb(a) || jsonb_build_object(
		  'user_email', COALESCE(NULLIF(a.user_email, ''), u.email),
		  'user_name', COALESCE(NULLIF(a.user_name, ''), u.full_name))
		FROM audit_log_history a
		LEFT JOIN users u ON u.id::text = a.actor_id
		WHERE a.deleted_at IS NULL
		  AND ($1::uuid IS NULL OR a.tenant_id = $1)
		  AND (COALESCE(cardinality($2::text[]), 0) = 0 OR a.action = ANY($2))
		  AND ($3::timestamptz IS NULL OR a.created_at >= $3)
		  AND ($5::timestamptz IS NULL OR (a.created_at, a.id::text) < ($5::timestamptz, $6::text))
		ORDER BY a.created_at DESC, a.id::text DESC
		LIMIT $4`, tenantFilter, actions, since, limit, before, beforeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectJSONRows(rows)
}

func (r *Repository) AccessRows(ctx context.Context, tenantID, entity string, limit int) ([]map[string]any, error) {
	table := map[string]string{"Role": "roles", "UserRole": "user_roles"}[entity]
	if table == "" {
		return nil, apperr.Validation("unsupported access entity")
	}
	ctx = appdb.WithReadOnly(ctx)
	var tenantFilter any
	if tenantID != "" {
		tenantFilter = tenantID
	}
	filter := "($1::uuid IS NULL OR r.tenant_id = $1 OR r.tenant_id IS NULL)"
	rows, err := r.db.Query(ctx, "SELECT to_jsonb(r) FROM "+table+" r WHERE r.deleted_at IS NULL AND "+filter+" ORDER BY r.created_at DESC, r.id DESC LIMIT $2", tenantFilter, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectJSONRows(rows)
}

func collectJSONRows(rows pgx.Rows) ([]map[string]any, error) {
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (map[string]any, error) {
		var raw []byte
		if err := row.Scan(&raw); err != nil {
			return nil, err
		}
		var entry map[string]any
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil, err
		}
		return entry, nil
	})
}

// bootTime records the server start time for uptime calculation.
var bootTime = time.Now()

// SystemHealth returns process/DB health metrics.
func (r *Repository) SystemHealth(ctx context.Context) (map[string]any, error) {
	ctx = appdb.WithReadOnly(ctx)
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	dbStatus := "healthy"
	dbLatencyMs := int64(0)
	start := time.Now()
	row := r.db.QueryRow(ctx, `SELECT 1`)
	var probe int
	if err := row.Scan(&probe); err != nil {
		dbStatus = "degraded"
		logging.InfraEvent(
			ctx,
			slog.LevelError,
			"platformadmin.system_health.db_probe_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "platformadmin.Repository.SystemHealth"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("module", "platformadmin"),
			slog.String("operation", "system_health_db_probe"),
		)
	} else {
		dbLatencyMs = time.Since(start).Milliseconds()
	}

	return map[string]any{
		"uptime":      int64(time.Since(bootTime).Seconds()),
		"dbStatus":    dbStatus,
		"dbLatencyMs": dbLatencyMs,
		"memAllocMB":  mem.Alloc / 1024 / 1024,
		"goroutines":  runtime.NumGoroutine(),
	}, nil
}

// maxTenantSummaryRows bounds TenantSummaries so platform admin listing cannot
// stream an unbounded table into memory at once.
const maxTenantSummaryRows = 1000

// TenantSummaries returns one row per live tenant with everything the
// operator's tenants list shows — identity, plan, status, scale (companies,
// users, employees, modules), owner, countries/currencies and last sign-in —
// in a single statement using pre-aggregated CTEs grouped by tenant_id.
// Deleted rows are never counted. The employee counts are HR's
// (activeEmployees, by tenant id); a tenant missing from it counts 0.
func (r *Repository) TenantSummaries(ctx context.Context, activeEmployees map[string]int64) ([]map[string]any, error) {
	ctx = appdb.WithReadOnly(ctx)
	rows, err := r.db.Query(ctx, `
		WITH company_stats AS (
		  SELECT c.tenant_id,
		         COUNT(*) AS company_count,
		         COALESCE(array_agg(DISTINCT c.country) FILTER (WHERE COALESCE(c.country, '') <> ''), '{}') AS countries,
		         COALESCE(array_agg(DISTINCT upper(c.currency)) FILTER (WHERE COALESCE(c.currency, '') <> ''), '{}') AS currencies
		    FROM companies c
		   WHERE c.deleted_at IS NULL
		   GROUP BY c.tenant_id
		),
		user_stats AS (
		  SELECT u.tenant_id,
		         COUNT(*) AS user_count,
		         MAX(GREATEST(u.last_login_at, u.last_login)) AS last_login_at
		    FROM users u
		   WHERE u.deleted_at IS NULL
		     AND NOT COALESCE(u.is_service, FALSE)
		   GROUP BY u.tenant_id
		),
		module_stats AS (
		  SELECT tm.tenant_id,
		         COUNT(DISTINCT tm.module_id) AS module_count
		    FROM tenant_modules tm
		   WHERE tm.deleted_at IS NULL
		     AND tm.company_id IS NULL
		     AND COALESCE(tm.status, 'active') = 'active'
		     AND tm.enabled
		   GROUP BY tm.tenant_id
		),
		tenant_owners AS (
		  SELECT DISTINCT ON (ou.tenant_id)
		         ou.tenant_id,
		         ou.email,
		         ou.full_name
		    FROM users ou
		    JOIN tenants t2 ON t2.id = ou.tenant_id AND t2.deleted_at IS NULL
		    LEFT JOIN user_roles ur
		      ON ur.auth_user_id = ou.id::text
		     AND ur.tenant_id = ou.tenant_id
		     AND ur.deleted_at IS NULL
		     AND ur.role_type = 'tenant_admin'
		   WHERE ou.deleted_at IS NULL
		     AND (ou.id::text = t2.created_by_id OR ur.auth_user_id IS NOT NULL)
		   ORDER BY ou.tenant_id, (ou.id::text = t2.created_by_id) DESC, ou.created_at, ou.id
		)
		SELECT jsonb_build_object(
		  'id', t.id::text,
		  'name', t.name,
		  'host', t.host,
		  'code', t.code,
		  'logo_url', t.logo_url,
		  'industry', t.industry,
		  'subscription_plan', t.subscription_plan,
		  'subscription_status', t.subscription_status,
		  'is_active', COALESCE(t.is_active, TRUE),
		  'created_at', t.created_at,
		  'company_count', COALESCE(c.company_count, 0),
		  'countries', COALESCE(c.countries, '{}'::text[]),
		  'currencies', COALESCE(c.currencies, '{}'::text[]),
		  'user_count', COALESCE(u.user_count, 0),
		  'last_login_at', u.last_login_at,
		  'module_count', COALESCE(m.module_count, 0),
		  'owner_email', o.email,
		  'owner_name', o.full_name)
		FROM tenants t
		LEFT JOIN company_stats c ON c.tenant_id = t.id
		LEFT JOIN user_stats u ON u.tenant_id = t.id
		LEFT JOIN module_stats m ON m.tenant_id = t.id
		LEFT JOIN tenant_owners o ON o.tenant_id = t.id
		WHERE t.deleted_at IS NULL
		ORDER BY t.created_at DESC, t.id
		LIMIT $1`, maxTenantSummaryRows)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	summaries, err := collectJSONRows(rows)
	if err != nil {
		return nil, err
	}
	for _, s := range summaries {
		id, _ := s["id"].(string)
		// The JSON number the statement's own counts decode to.
		s["employee_count"] = float64(activeEmployees[id])
	}
	return summaries, nil
}

// SetTenantActive suspends (active=false) or reactivates a live tenant and
// returns its name. A suspended tenant's users are refused on their next
// request; its data is untouched.
func (r *Repository) SetTenantActive(ctx context.Context, tenantID string, active bool) (string, error) {
	var name string
	// The system tenant holds platform-owned records; it is never suspended.
	err := r.db.QueryRow(ctx, `
		UPDATE tenants SET is_active = $2, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND (COALESCE(is_system, FALSE) = FALSE OR $2)
		RETURNING name`, tenantID, active).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", r.missingOrSystemTenant(ctx, tenantID)
	}
	return name, err
}

// missingOrSystemTenant explains why a suspend or delete matched no row.
func (r *Repository) missingOrSystemTenant(ctx context.Context, tenantID string) error {
	var system bool
	err := r.db.QueryRow(ctx, `SELECT COALESCE(is_system, FALSE) FROM tenants WHERE id = $1 AND deleted_at IS NULL`, tenantID).Scan(&system)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("Tenant", tenantID)
	}
	if err != nil {
		return err
	}
	if system {
		return apperr.Validation("the system workspace cannot be suspended or deleted")
	}
	return apperr.NotFound("Tenant", tenantID)
}

// DeleteTenant soft-deletes a live tenant after checking the typed name, and
// returns the tenant's name.
func (r *Repository) DeleteTenant(ctx context.Context, tenantID, confirmationName string) (string, error) {
	var name string
	err := r.db.QueryRow(ctx, `
		UPDATE tenants SET deleted_at = NOW(), is_active = FALSE, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND COALESCE(is_system, FALSE) = FALSE
		  AND BTRIM(name) = BTRIM($2::text)
		RETURNING name`, tenantID, confirmationName).Scan(&name)
	if err == nil {
		return name, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var system bool
	err = r.db.QueryRow(ctx, `SELECT name, COALESCE(is_system, FALSE) FROM tenants WHERE id = $1 AND deleted_at IS NULL`, tenantID).Scan(&name, &system)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("Tenant", tenantID)
	}
	if err != nil {
		return "", err
	}
	if system {
		return "", apperr.Validation("the system workspace cannot be suspended or deleted")
	}
	return "", apperr.BadRequest("confirmation name does not match the tenant name")
}
