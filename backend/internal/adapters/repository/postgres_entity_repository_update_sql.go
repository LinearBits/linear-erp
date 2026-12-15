package repository

import (
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func payloadAllowsSoftRestore(payload map[string]any, keys []string) bool {
	deletedAt, hasDeletedAt := payload["deleted_at"]
	if !hasDeletedAt || deletedAt != nil {
		return false
	}
	for _, field := range keys {
		switch field {
		case "deleted_at", "archived", "archived_at", "archived_by_id", "archive_reason", "updated_at":
		default:
			return false
		}
	}
	return true
}

func appendScopedEntityWhere(where string, args []any, entityKey string, scope tenant.Scope, excludeDeleted bool) (string, []any) {
	if excludeDeleted && entitypolicy.IsSoftDeletable(entityKey) {
		where += " AND deleted_at IS NULL"
	}
	behavior := entitypolicy.GetBehavior(entityKey)
	// An update stays on the caller's own tenant: platform-seeded rows of a
	// global entity (tenant_id IS NULL) are read by every tenant, written by none.
	if scope.TenantID != "" && behavior.TenantScoped {
		args = append(args, scope.TenantID)
		where += fmt.Sprintf(" AND tenant_id = $%d", len(args))
	}
	if scope.CompanyID != "" && behavior.CompanyScoped {
		args = append(args, scope.CompanyID)
		where += fmt.Sprintf(" AND company_id = $%d", len(args))
	}
	if ownTenantRowOnly(entityKey, scope) {
		args = append(args, scope.TenantID)
		where += fmt.Sprintf(" AND id = $%d", len(args))
	}
	return where, args
}
