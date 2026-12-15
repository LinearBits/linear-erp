package rolelevel

import "strings"

// CanAssign reports whether callerRole may grant targetRole: only a role it
// ranks strictly above (platform_admin may grant any ranked role). A role
// without a rank is never granted, and never grants.
func CanAssign(callerRole, targetRole string) bool {
	if targetRole == "" {
		return true
	}
	targetLevel := grantLevel(targetRole)
	if targetLevel >= 999 {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(callerRole), "platform_admin") {
		return true
	}
	callerLevel := grantLevel(callerRole)
	return callerLevel < 999 && callerLevel < targetLevel
}

// grantLevel is AssignmentLevel for granting. "admin" is an old name of the
// workspace owner: every scope check (tenant.IsTenantAdminRole) and the
// permission catalog read it as tenant_admin, so it is granted as one. Ranked
// as the company admin the catalog lists it beside, an owner could hand out a
// second owner under that name.
func grantLevel(role string) int {
	if strings.EqualFold(strings.TrimSpace(role), "admin") {
		return AssignmentLevel("tenant_admin")
	}
	return AssignmentLevel(role)
}
