package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

// defaultLeaveTypes let staff ask for leave from a new company's first day.
// The allowances are a starting point the owner edits, not legal advice.
var defaultLeaveTypes = []struct {
	name, description string
	days              float64
}{
	{"Annual leave", "Paid holiday", 21},
	{"Sick leave", "Paid time off when ill", 10},
}

// SeedDefaultLeaveTypes gives a company without any leave type the default
// ones. A company that has one, even archived, is left as it is.
func SeedDefaultLeaveTypes(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string) error {
	rows, _, err := repo.List(ctx, "LeaveType", map[string]any{
		"tenant_id": tenantID, "company_id": companyID, "include_archived": true, "__skip_total": true,
	}, 1, 0)
	if err != nil || len(rows) > 0 {
		return err
	}
	for _, leave := range defaultLeaveTypes {
		err := createRecord(rulehooks.Settled(ctx), repo, "LeaveType", map[string]any{
			"id": uuid.NewString(), "tenant_id": tenantID, "company_id": companyID,
			"name": leave.name, "description": leave.description,
			"days_per_year": leave.days, "is_paid": true, "is_active": true,
		})
		if err != nil && !pgerr.IsUniqueViolation(err) {
			return err
		}
	}
	return nil
}
