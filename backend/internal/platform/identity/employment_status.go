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
