package authcore

import (
	"log/slog"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type Action string

const (
	ActionView      Action = "view"
	ActionCreate    Action = "create"
	ActionEdit      Action = "edit"
	ActionDelete    Action = "delete"
	ActionExport    Action = "export"
	ActionImport    Action = "import"
	ActionAdmin     Action = "admin"
	ActionArchive   Action = "archive"
	ActionRestore   Action = "restore"
	ActionVoid      Action = "void"
	ActionApprove   Action = "approve"
	ActionConfigure Action = "configure"
	ActionManage    Action = "manage"
	ActionAssign    Action = "assign"
	ActionAccess    Action = "access"
	ActionPublish   Action = "publish"
	// ActionReceive receives goods against a purchase order (receivePurchaseOrder).
	ActionReceive  Action = "receive"
	ActionPlatform Action = "platform"
)

type Permission struct {
	Resource string
	Action   Action
}

type RolePermissions struct {
	Name        string
	Permissions map[string]map[Action]bool
}

var (
	roleRegistryMu sync.RWMutex
	roleRegistry   = map[string]*RolePermissions{
		// platform_admin: system owner / operator (full access in RBAC; data scope rules live in tenant/http/repository).
		"platform_admin": superAdminRole(),
		"tenant_admin":   tenantAdminRole(),
		"admin":          tenantAdminRole(),
		// owner is treated as tenant-admin-equivalent by tenant scope code
		// (tenant.IsTenantAdminRole); register it here so HasPermission resolves
		// it to tenant_admin permissions instead of logging unknown_role + denying.
		"owner":             tenantAdminRole(),
		"company_admin":     companyAdminRole(),
		"accountant":        accountantRole(),
		"inventory_manager": inventoryManagerRole(),
		"manager":           managerRole(),
		"supervisor":        supervisorRole(),
		"cashier":           cashierRole(),
		"pos_cashier":       cashierRole(),
		"pos_user":          cashierRole(),
		// Cashier PIN login stamps the session JWT with these markers
		// (pos_session RoleSupervisor / RolePosAdmin), not the ERP role name.
		// An unregistered marker is an unknown role, so every till call
		// (getPosInitData, sessionOperations) 403s.
		"pos_supervisor":  posSessionSupervisorRole(),
		"pos_admin":       companyAdminRole(),
		"sales_rep":       salesRepRole(),
		"inventory_staff": inventoryStaffRole(),
		"inventory_clerk": inventoryClerkRole(),
		"setup_admin":     setupAdminRole(),
		"viewer":          viewerRole(),
		"employee":        employeeRole(),
		"read_only":       readOnlyRole(),
		"customer":        customerRole(),
		// Knowledge base roles
		"kb_admin":    kbAdminRole(),
		"kb_editor":   kbEditorRole(),
		"kb_author":   kbAuthorRole(),
		"kb_reviewer": kbReviewerRole(),
		"api_key":     apiKeyRole(),
	}
)

// resolveResource returns the canonical resource key for resource, applying the
// catalog aliases generated from shared/rbac/manifest.yaml.
func resolveResource(resource string) string {
	r := strings.ToLower(strings.TrimSpace(resource))
	if canon, ok := generatedResourceAliases[r]; ok {
		return canon
	}
	return r
}

func HasPermission(role, resource string, action Action) bool {
	roleRegistryMu.RLock()
	roleDef, ok := roleRegistry[strings.ToLower(role)]
	roleRegistryMu.RUnlock()
	if !ok {
		logging.InfraEvent(
			logging.RootContext("auth", "rbac"),
			slog.LevelWarn, "auth.rbac.unknown_role",
			slog.String("module", "auth"),
			slog.String("operation", "has_permission"),
			slog.String("failure_location", "auth.rbac.HasPermission"),
			slog.String("role", role),
			slog.String("resource", resource),
			slog.String("action", string(action)),
		)
		return false
	}

	// Module/nav permission keys (e.g. "hr", "companies") are stored literally and
	// must win over alias resolution (manifest maps hr → employee for entity CRUD).
	rawRes := strings.ToLower(strings.TrimSpace(resource))
	if resPerms, exists := roleDef.Permissions[rawRes]; exists {
		if resPerms["*"] || resPerms[ActionAdmin] {
			return true
		}
		if resPerms[action] {
			return true
		}
	}

	canonicalRes := resolveResource(resource)

	// A specific resource entry is authoritative and OVERRIDES the wildcard,
	// so restrictive entries (e.g. company_admin systemsetting view-only) hold.
	if resPerms, exists := roleDef.Permissions[canonicalRes]; exists {
		if resPerms["*"] || resPerms[ActionAdmin] {
			return true
		}
		return resPerms[action]
	}

	// No specific entry: fall back to the wildcard grant.
	if perms, exists := roleDef.Permissions["*"]; exists {
		if perms[action] || perms["*"] {
			return true
		}
	}
	return false
}
