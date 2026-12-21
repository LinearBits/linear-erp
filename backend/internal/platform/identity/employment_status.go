package identity

import "strings"

// EmploymentWorksTill reports whether an employment status lets the person
// sign in at a till, be offered as an approver and approve with their PIN:
// active, on probation, or unset. Everyone else (on leave, inactive, resigned,
// terminated, a value nobody knows) is refused.
func EmploymentWorksTill(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "active", "probation":
		return true
	}
	return false
}

// EmploymentWorksTillSQL is EmploymentWorksTill as a SQL condition on the
// employment status column expression.
func EmploymentWorksTillSQL(column string) string {
	return "LOWER(BTRIM(COALESCE(" + column + ", ''))) IN ('', 'active', 'probation')"
}

// RoleWorksTill reports whether a role lets its holder sign in at a till:
// shop and stock staff, and everyone above them. A custom role does by its own
// grants.
func RoleWorksTill(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "platform_admin", "company_admin", "tenant_admin", "admin", "manager", "supervisor",
		"cashier", "sales_rep", "inventory_staff", "inventory_clerk", "inventory_manager":
		return true
	}
	return false
}
