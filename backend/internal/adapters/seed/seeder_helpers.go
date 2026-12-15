package seed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func (s *Seeder) tableColumns(ctx context.Context, tableName string) (map[string]bool, error) {
	rows, err := s.exec.Query(ctx,
		`SELECT c.column_name
FROM information_schema.columns c
JOIN pg_class t ON t.oid = to_regclass(quote_ident($1))
JOIN pg_namespace n ON n.oid = t.relnamespace
WHERE c.table_schema = n.nspname AND c.table_name = t.relname`,
		tableName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string]bool)
	for rows.Next() {
		var col string
		if err := rows.Scan(&col); err != nil {
			return nil, err
		}
		m[col] = true
	}
	return m, rows.Err()
}

func (s *Seeder) validateTenantModulesByExistingModules(ctx context.Context, records []map[string]any) error {
	rows, err := s.exec.Query(ctx, "SELECT id FROM modules")
	if err != nil {
		return fmt.Errorf("query modules for tenant_modules validation: %w", err)
	}
	defer rows.Close()
	modIDs := make(map[string]struct{})
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("scan module id for tenant_modules validation: %w", err)
		}
		modIDs[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate modules for tenant_modules validation: %w", err)
	}
	for i, r := range records {
		mid, _ := r["module_id"].(string)
		if mid == "" {
			continue
		}
		if _, ok := modIDs[mid]; !ok {
			return fmt.Errorf(
				"tenant_modules.json: item at index %d (id=%v): module_id %q not found in modules table",
				i,
				r["id"],
				mid,
			)
		}
	}
	return nil
}

func (s *Seeder) backfillTenantID(
	ctx context.Context,
	tableName string,
	records []map[string]any,
) ([]map[string]any, error) {
	// Cache to avoid repeated queries for the same company_id.
	companyTenant := make(map[string]string)

	for _, rec := range records {
		tid, _ := rec["tenant_id"].(string)
		if tid != "" {
			continue
		}
		// Try to resolve from company_id.
		cid, _ := rec["company_id"].(string)
		if cid != "" {
			if cached, ok := companyTenant[cid]; ok {
				if cached != "" {
					rec["tenant_id"] = cached
				}
				continue
			}
			var resolved string
			err := s.exec.QueryRow(ctx, "SELECT COALESCE(tenant_id::text,'') FROM companies WHERE id = $1 LIMIT 1", cid).
				Scan(&resolved)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("resolve tenant by company_id %s: %w", cid, err)
			}
			companyTenant[cid] = resolved
			if err == nil && resolved != "" {
				rec["tenant_id"] = resolved
				lctx := logging.WithOperation(ctx, "seed", "backfill_tenant")
				logging.InfraEvent(
					lctx, slog.LevelDebug, "seed.tenant_backfill.resolved",
					slog.String("company_id", cid),
					slog.String("tenant_id", resolved),
				)
				continue
			}
		}
		// Suppress noisy warnings for global/system rows that intentionally have no tenant/company.
		level := slog.LevelWarn
		if cid == "" || tableName == "currencies" || tableName == "roles" || tableName == "modules" ||
			tableName == "subscription_plans" ||
			tableName == "tenants" {
			level = slog.LevelDebug
		}

		lctx := logging.WithOperation(ctx, "seed", "backfill_tenant")
		logging.InfraEvent(
			lctx, level, "seed.tenant_backfill.null_tenant",
			slog.Any("record_id", rec["id"]),
			slog.String("company_id", cid),
			slog.String("table", tableName),
		)
	}
	return records, nil
}
