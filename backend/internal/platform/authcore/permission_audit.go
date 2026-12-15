package authcore

import (
	"context"
	"strings"
	"sync"

	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var (
	globalPermissionAuditMu sync.RWMutex
	globalPermissionAudit   platformaudit.Writer
)

// SetPermissionAuditWriter registers the audit writer used to record RBAC denials.
// Call once during app startup after the audit pool is initialized.
func SetPermissionAuditWriter(w platformaudit.Writer) {
	globalPermissionAuditMu.Lock()
	globalPermissionAudit = w
	globalPermissionAuditMu.Unlock()
}

func getPermissionAuditWriter() platformaudit.Writer {
	globalPermissionAuditMu.RLock()
	defer globalPermissionAuditMu.RUnlock()
	return globalPermissionAudit
}

func actorIDFromContext(ctx context.Context) string {
	if claims, _ := ctx.Value(ClaimsContextKey).(*Claims); claims != nil {
		if id := strings.TrimSpace(claims.UserID); id != "" {
			return id
		}
		if id := strings.TrimSpace(claims.Subject); id != "" {
			return id
		}
	}
	if scope := tenant.FromContext(ctx); scope.UserID != "" {
		return scope.UserID
	}
	return logging.UserIDFromContext(ctx)
}

func auditPermissionDenied(ctx context.Context, resource string, action Action, role, reason string) {
	w := getPermissionAuditWriter()
	if w == nil {
		return
	}
	payload := map[string]any{
		"resource": resource,
		"action":   string(action),
		"role":     role,
		"reason":   reason,
	}
	if roleID := roleIDFromContext(ctx); roleID != "" {
		payload["role_id"] = roleID
	}
	w.Write(ctx, "Auth", actorIDFromContext(ctx), "permission_denied", payload)
}

// AuditUserRoleAssignment records user role grant/revoke events.
func AuditUserRoleAssignment(ctx context.Context, rowID, action string, payload map[string]any) {
	w := getPermissionAuditWriter()
	if w == nil || rowID == "" {
		return
	}
	w.Write(ctx, "UserRole", rowID, action, payload)
}
