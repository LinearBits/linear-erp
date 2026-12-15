package entitypolicy

import "strings"

// EmploymentStatuses are the values of employees.employment_status (the
// table's CHECK constraint holds the same list). Payroll pays active,
// probation and on_leave staff in full; terminated and resigned staff up to
// their termination_date; inactive staff not at all.
var EmploymentStatuses = []string{"active", "probation", "on_leave", "inactive", "terminated", "resigned"}

// NormalizeEmploymentStatus returns the canonical employment status for raw
// (trimmed, lower-cased) and whether it is one of EmploymentStatuses.
func NormalizeEmploymentStatus(raw string) (string, bool) {
	status := strings.ToLower(strings.TrimSpace(raw))
	for _, s := range EmploymentStatuses {
		if s == status {
			return status, true
		}
	}
	return status, false
}

// EmploymentStatusList is EmploymentStatuses as a human-readable list, for
// validation messages.
func EmploymentStatusList() string {
	return strings.Join(EmploymentStatuses, ", ")
}
