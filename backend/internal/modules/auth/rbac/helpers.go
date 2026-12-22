package rbac

import (
	"strings"

	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var actionMap = map[string]struct {
	res string
	act platformauth.Action
}{
	"void_sale":        {"sale", platformauth.ActionVoid},
	"void_transaction": {"sale", platformauth.ActionVoid},
	"apply_discount":   {"sale", platformauth.ActionEdit},
	"refund":           {"return", platformauth.ActionCreate},
	"process_return":   {"return", platformauth.ActionCreate},
	"open_cash_drawer": {"pos", platformauth.ActionEdit},
	"override_price":   {"product", platformauth.ActionEdit},
	"view_reports":     {"report", platformauth.ActionView},
	"manage_users":     {"employee", platformauth.ActionEdit},
	"export_data":      {"report", platformauth.ActionExport},
}

func securityActionToPermission(action string) (string, platformauth.Action) {
	if m, ok := actionMap[action]; ok {
		return m.res, m.act
	}
	return "_unknown", platformauth.ActionAdmin
}

var getUserRolesAllowedTypes = map[string]struct{}{
	"platform_admin": {},
	"tenant_admin":   {},
	"owner":          {},
	"admin":          {},
	"company_admin":  {},
	"manager":        {},
}

func mayListUserRoles(role string) bool {
	_, ok := getUserRolesAllowedTypes[strings.ToLower(role)]
	return ok
}

func normalizeRoleType(roleType string) string {
	rt := strings.ToLower(strings.TrimSpace(roleType))
	switch rt {
	case "":
		return "read_only"
	default:
		return rt
	}
}

func canManageRoles(callerRole string) bool {
	cr := strings.ToLower(strings.TrimSpace(callerRole))
	if tenant.IsPlatformAdminRole(cr) {
		return true
	}
	switch cr {
	case "tenant_admin", "owner", "admin", "company_admin", "manager":
		return true
	default:
		return false
	}
}
