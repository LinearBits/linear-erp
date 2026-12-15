package tenant

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// WithRowScope copies tenant_id and company_id from a stored row onto the
// request scope and the log context. Logging keeps the trimmed IDs even when
// WithScope later sanitizes a placeholder.
func WithRowScope(ctx context.Context, row map[string]any) context.Context {
	scope := FromContext(ctx)
	scope.TenantID = strings.TrimSpace(conv.AsString(row["tenant_id"]))
	scope.CompanyID = strings.TrimSpace(conv.AsString(row["company_id"]))
	ctx = WithScope(ctx, scope)
	ctx = logging.WithTenantID(ctx, scope.TenantID)
	return logging.WithCompanyID(ctx, scope.CompanyID)
}
