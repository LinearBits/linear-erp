package rbac

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// carryTillRole moves the till role on the person's employee record along with
// the account role it was copied from. An invited member's record is created
// with their role as its till role; left behind when the role changes or ends,
// it kept a demoted manager approving at the till and let somebody whose role
// was removed go on selling there. A till role that differs from the previous
// account role was given on its own and stays.
func (s *Service) carryTillRole(ctx context.Context, previous, updated map[string]any) error {
	if previous == nil || updated == nil {
		return nil
	}
	was, next := assignmentRoleType(previous), assignmentRoleType(updated)
	if !userRoleAdministrativelyActive(updated) {
		next = ""
	}
	userID := strings.TrimSpace(conv.AsString(updated["auth_user_id"]))
	if was == "" || was == next || userID == "" {
		return nil
	}
	return s.replaceTillRole(ctx, userID, conv.AsString(updated["tenant_id"]), conv.AsString(updated["company_id"]), was, next)
}

func (s *Service) replaceTillRole(ctx context.Context, userID, tenantID, companyID, was, next string) error {
	filters := map[string]any{
		"user_id": userID, "include_archived": true, "__full_row": true, "__skip_total": true,
	}
	if tenantID = strings.TrimSpace(tenantID); tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	if companyID = strings.TrimSpace(companyID); companyID != "" {
		filters["company_id"] = companyID
	}
	records, _, err := s.crud.List(ctx, "Employee", filters, maxRoleAssignmentRows, 0)
	if err != nil {
		return apperr.Wrap("look up the person's employee records", err)
	}
	var role any
	if next != "" {
		role = next
	}
	for _, record := range records {
		if !strings.EqualFold(strings.TrimSpace(conv.AsString(record["pos_role"])), was) {
			continue
		}
		if _, err := s.crud.Update(ctx, "Employee", conv.AsString(record["id"]), map[string]any{"pos_role": role}); err != nil {
			return apperr.Wrap("move the person's till role along with their role", err)
		}
	}
	return nil
}
