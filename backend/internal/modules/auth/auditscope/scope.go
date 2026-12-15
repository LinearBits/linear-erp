package auditscope

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ContextForAudit returns a context with tenant scope for durable audit writes.
// Tenant ID alone is sufficient; company is attached when known. Request context
// scope is preserved and used as fallback when user fields are incomplete.
func ContextForAudit(ctx context.Context, user *types.User) context.Context {
	existing := tenant.FromContext(ctx)
	scope := tenant.Scope{
		TenantID:         existing.TenantID,
		CompanyID:        existing.CompanyID,
		UserID:           existing.UserID,
		Role:             existing.Role,
		ImpersonatorID:   existing.ImpersonatorID,
		ImpersonatorRole: existing.ImpersonatorRole,
	}
	if user != nil {
		if tid := stringutil.FirstNonEmpty(
			strings.TrimSpace(user.TenantID),
			strings.TrimSpace(user.DefaultTenantID),
		); tid != "" {
			scope.TenantID = tid
		}
		if cid := strings.TrimSpace(user.DefaultCompanyID); cid != "" {
			scope.CompanyID = cid
		}
		if uid := strings.TrimSpace(user.ID); uid != "" {
			scope.UserID = uid
		}
	}
	if scope.TenantID == "" {
		return ctx
	}
	return tenant.WithScope(ctx, scope)
}
