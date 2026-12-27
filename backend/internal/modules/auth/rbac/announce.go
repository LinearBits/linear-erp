package rbac

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// announceRole tells workflows and the company's own rules what became of a
// person's role: previous is the assignment as it was, nil for a new one.
//
// An assignment in force that is given another role is a role given, so the
// rule on a new one decides about it too. One that had run out is on its way
// back from expired, though nothing recorded the end of it.
func announceRole(ctx context.Context, previous, assignment map[string]any) error {
	tenantID, companyID := conv.AsString(assignment["tenant_id"]), conv.AsString(assignment["company_id"])
	if strings.TrimSpace(tenantID) == "" {
		return nil
	}
	// A role in every company of the workspace is given in the caller's.
	ctx = tenant.WithRowScope(ctx, map[string]any{
		"tenant_id":  tenantID,
		"company_id": stringutil.FirstNonEmpty(companyID, tenant.FromContext(ctx).CompanyID),
	})
	id := conv.AsString(assignment["id"])
	if previous == nil {
		return crud.PublishCreated(ctx, "UserRole", id, assignment)
	}
	if userRoleAdministrativelyActive(previous) {
		if end, ends := assignmentTime(previous["expires_at"]); ends && !end.After(time.Now()) {
			previous = cloneAssignment(previous)
			previous["status"] = "expired"
		} else if userRoleAdministrativelyActive(assignment) && !sameRole(previous, assignment) {
			return crud.PublishCreated(ctx, "UserRole", id, assignment)
		}
	}
	return crud.PublishUpdated(ctx, "UserRole", id, previous, assignment)
}

func sameRole(a, b map[string]any) bool {
	return assignmentRoleType(a) == assignmentRoleType(b) &&
		strings.TrimSpace(conv.AsString(a["role_id"])) == strings.TrimSpace(conv.AsString(b["role_id"]))
}
