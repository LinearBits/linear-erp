package identity

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
)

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

// EmployeeWorksTill is EmploymentWorksTill for an employee record, which also
// stops working a till once its last working day (termination_date) has passed
// for its company. A record without that field is judged on its status alone.
func EmployeeWorksTill(ctx context.Context, companies companyday.CompanyReader, employee map[string]any, now time.Time) bool {
	return EmploymentWorksTill(conv.AsString(employee["employment_status"])) && !EmploymentOver(ctx, companies, employee, now)
}

// EmploymentOver reports whether an employee record's last working day has
// passed for its company.
func EmploymentOver(ctx context.Context, companies companyday.CompanyReader, employee map[string]any, now time.Time) bool {
	lastDay := employee["termination_date"]
	if conv.ToTime(lastDay).IsZero() {
		return false
	}
	return companyday.Over(lastDay, companyday.Today(ctx, companies, conv.AsString(employee["company_id"]), now))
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
