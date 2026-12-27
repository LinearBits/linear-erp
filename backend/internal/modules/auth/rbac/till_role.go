package rbac

import (
	"context"
	"slices"
	"strings"
	"time"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// carryTillRole moves the till role on the person's employee record along with
// the account role it was copied from. An invited member's record is created
// with their role as its till role; left behind when the role changes or ends,
// it kept a demoted manager approving at the till and let somebody whose role
// was removed go on selling there. A till role that differs from the previous
// account role was given on its own and stays. Somebody who loses one of
// several roles keeps the strongest other one that works a till.
func (s *Service) carryTillRole(ctx context.Context, previous, updated map[string]any) error {
	if previous == nil || updated == nil {
		return nil
	}
	was, next := assignmentRoleType(previous), assignmentRoleType(updated)
	if !userRoleAdministrativelyActive(updated) {
		next = ""
	}
	userID := strings.TrimSpace(conv.AsString(updated["member_id"]))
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
	for _, record := range records {
		if !strings.EqualFold(strings.TrimSpace(conv.AsString(record["pos_role"])), was) {
			continue
		}
		held, err := s.tillRolesHeld(ctx, userID, tenantID, conv.AsString(record["company_id"]))
		if err != nil {
			return err
		}
		if slices.Contains(held, was) {
			continue
		}
		var role any
		switch {
		case len(held) > 0:
			role = held[0]
		case next != "":
			role = next
		}
		moved, err := s.crud.Update(ctx, "Employee", conv.AsString(record["id"]), map[string]any{"pos_role": role})
		if err != nil {
			return apperr.Wrap("move the person's till role along with their role", err)
		}
		if err := authrepo.AnnounceEmployeeChange(ctx, moved); err != nil {
			return err
		}
	}
	return nil
}

// tillRolesHeld are the built-in role types that work a till among the roles
// the person holds in the company now, strongest first.
func (s *Service) tillRolesHeld(ctx context.Context, userID, tenantID, companyID string) ([]string, error) {
	rows, _, err := s.crud.List(ctx, "UserRole", map[string]any{
		"member_id": userID, "tenant_id": tenantID, "is_active": true, "__skip_total": true,
	}, maxRoleAssignmentRows, 0)
	if err != nil {
		return nil, apperr.Wrap("look up the person's roles", err)
	}
	held, _ := authrepo.EffectiveUserRoles(rows, tenant.Scope{TenantID: tenantID, CompanyID: companyID}, time.Now().UTC())
	roles := make([]string, 0, len(held))
	for _, row := range held {
		if role := assignmentRoleType(row); identity.RoleWorksTill(role) {
			roles = append(roles, role)
		}
	}
	return roles, nil
}
