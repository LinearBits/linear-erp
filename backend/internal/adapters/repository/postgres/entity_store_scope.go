package postgres

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/entityid"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func ScopePolicyForTable(table string) EntityScopePolicy {
	return EntityScopePolicy{
		TenantScoped:  tableRequiresTenantScope(table),
		CompanyScoped: tableRequiresCompanyScope(table),
	}
}

func tableRequiresTenantScope(table string) bool {
	key := normalizeTableName(table)
	switch key {
	case "tenant",
		"tenants",
		"module",
		"modules",
		"userrole",
		"userroles",
		"company",
		"companies",
		"user",
		"users",
		"workspacemember",
		"workspacemembers",
		"auditlog",
		"auditlogs":
		return false
	default:
		return true
	}
}

// tableHasOptionalTenantColumn names the tables that carry tenant_id without
// requiring one on every call: platform operators and jobs read them across
// tenants. A by-id read or write that does name a tenant is still pinned to
// it (pinsTenant): without the predicate the tenant argument was ignored and
// only row-level security stood between a caller and another tenant's row,
// and row-level security is off for platform and job contexts.
func tableHasOptionalTenantColumn(table string) bool {
	switch normalizeTableName(table) {
	case "company", "companies", "user", "users", "workspacemember", "workspacemembers", "userrole", "userroles", "auditlog", "auditlogs":
		return true
	default:
		return false
	}
}

// pinsTenant reports whether a by-id statement on table must carry
// "tenant_id = <tenantID>".
func pinsTenant(table string, required bool, tenantID string) bool {
	return required || (strings.TrimSpace(tenantID) != "" && tableHasOptionalTenantColumn(table))
}

func tableRequiresCompanyScope(table string) bool {
	key := normalizeTableName(table)
	switch key {
	case "tenant", "tenants", "module", "modules", "company", "companies", "userrole", "userroles":
		return false
	default:
		return true
	}
}

func BuildIDScopeWhere(id string, scope tenant.Scope, behavior EntityScopeBehavior, opts IDScopeWhereOptions) (string, []any, error) {
	validID, err := entityid.ValidateParam("id", id)
	if err != nil {
		return "", nil, err
	}
	args := []any{validID}
	where := "id = $1"

	if opts.IncludeArchivedOrDeleted {
		states := make([]string, 0, 2)
		if behavior.Archivable {
			states = append(states, "archived = TRUE")
		}
		if behavior.SoftDeletable {
			states = append(states, "deleted_at IS NOT NULL")
		}
		if len(states) > 0 {
			where += " AND (" + strings.Join(states, " OR ") + ")"
		}
	} else if !opts.SkipSoftDeleteGuard && behavior.SoftDeletable {
		where += " AND deleted_at IS NULL"
	}

	if scope.TenantID != "" && behavior.TenantScoped {
		args = append(args, scope.TenantID)
		if behavior.IncludesNullTenantRows {
			where += fmt.Sprintf(" AND (tenant_id = $%d OR tenant_id IS NULL)", len(args))
		} else {
			where += fmt.Sprintf(" AND tenant_id = $%d", len(args))
		}
	}
	if scope.CompanyID != "" && behavior.CompanyScoped {
		args = append(args, scope.CompanyID)
		if opts.IncludeGlobalRows && behavior.IncludesNullTenantRows {
			where += fmt.Sprintf(" AND (company_id = $%d OR (tenant_id IS NULL AND company_id IS NULL))", len(args))
		} else {
			where += fmt.Sprintf(" AND company_id = $%d", len(args))
		}
	}
	if col := strings.TrimSpace(opts.OwnerColumn); col != "" {
		if !isSafeSQLIdent(col) {
			return "", nil, fmt.Errorf("invalid owner column")
		}
		args = append(args, opts.OwnerID)
		where += fmt.Sprintf(" AND %s = $%d", col, len(args))
	}

	return where, args, nil
}

func isSafeSQLIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_':
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

func scanJSONRows(rows pgx.Rows, initialCap int) ([]json.RawMessage, int64, error) {
	if initialCap < 0 {
		initialCap = 0
	}
	out := make([]json.RawMessage, 0, initialCap)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		out = append(out, json.RawMessage(append([]byte(nil), raw...)))
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, 0, nil
}

func normalizeWhereClause(whereSQL string) string {
	where := strings.TrimSpace(whereSQL)
	if where == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToUpper(where), "WHERE ") {
		return where
	}
	return "WHERE " + where
}
