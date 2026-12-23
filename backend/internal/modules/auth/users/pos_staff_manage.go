package users

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// tillPerson loads an employee of the caller's company and the account they
// sign in with (nil without one), refusing an account the caller does not rank
// above.
func (s *Service) tillPerson(ctx context.Context, scope tenant.Scope, employeeID string) (map[string]any, *types.User, error) {
	employeeID = strings.TrimSpace(employeeID)
	if employeeID == "" {
		return nil, nil, apperr.Validation("employee_id is required")
	}
	employee, err := s.crud.Get(ctx, "Employee", employeeID)
	if err != nil {
		return nil, nil, err
	}
	company := strings.TrimSpace(conv.AsString(employee["company_id"]))
	if employee == nil || (scope.CompanyID != "" && company != strings.TrimSpace(scope.CompanyID)) {
		return nil, nil, apperr.NotFound("Employee", employeeID)
	}
	userID := strings.TrimSpace(conv.AsString(employee["user_id"]))
	if userID == "" {
		return employee, nil, nil
	}
	account, err := s.userRepo.FindByID(ctx, userID)
	if errors.Is(err, types.ErrUserNotFound) {
		return employee, nil, nil
	}
	if err != nil {
		return nil, nil, logging.LogInfraErrorAndReturn(ctx, "auth.pos_staff.account_failed", "auth.service", "find_by_id", err)
	}
	if err := s.assertCanManageUser(ctx, scope, account, true); err != nil {
		return nil, nil, err
	}
	return employee, account, nil
}

// tillRoleInCompany is the role the account works the till with in the caller's
// company: the strongest it holds there, or across the whole workspace, that
// opens a till. Without one it is the strongest role held, "" for none.
func (s *Service) tillRoleInCompany(ctx context.Context, scope tenant.Scope, account *types.User) (string, error) {
	held, err := s.userRepo.GetRoleForCompany(ctx, account.ID, strings.TrimSpace(scope.CompanyID))
	if err == nil && held == nil {
		held, err = s.userRepo.GetResolvedRoleIdentity(tenant.WithScope(ctx, scope), account.ID)
		if held != nil && strings.TrimSpace(held.CompanyID) != "" {
			held = nil
		}
	}
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "auth.pos_staff.role_failed", "auth.service", "get_role_for_company", err)
	}
	grants := held.Grants()
	for _, g := range grants {
		if identity.RoleWorksTill(g.Base()) {
			return g.Base(), nil
		}
	}
	if len(grants) == 0 {
		return "", nil
	}
	return grants[0].Base(), nil
}

// errRoleFromAccount refuses a till role for a person whose ERP account decides
// it: the till reads the account's role, so a second one here would say
// something that is not so.
func errRoleFromAccount(role string) error {
	return apperr.Validation("this person's role comes from their account; change it under Access → People").
		WithDetails(map[string]any{"field": "pos_role", "reason": "role_from_account", "role": role})
}

// admitMember prepares till access for somebody who already has an ERP
// account. An account whose role works a till keeps that role there; any other
// lets the person in as a cashier.
func (s *Service) admitMember(ctx context.Context, scope tenant.Scope, member *types.User, posRole string, access map[string]any) error {
	role, err := s.tillRoleInCompany(ctx, scope, member)
	if err != nil {
		return err
	}
	if member.PosOnly || !identity.RoleWorksTill(role) {
		if posRole != "cashier" && !member.PosOnly {
			return errRoleFromAccount(role)
		}
		return nil
	}
	delete(access, "pos_role")
	return nil
}

// UpdatePosStaff changes a person's till role, badge, or the locations and
// registers they may work. The role of a till-only sign-in moves its account
// role too; anyone else's comes from their ERP account.
func (s *Service) UpdatePosStaff(ctx context.Context, req types.UpdatePosStaffRequest) (*types.CreatePosStaffResponse, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return nil, err
	}
	employee, account, err := s.tillPerson(ctx, resolved.Scope, req.EmployeeID)
	if err != nil {
		return nil, err
	}
	if account == nil {
		return nil, apperr.Validation("this person has no till access yet")
	}
	changes := map[string]any{}
	if req.BadgeID != nil {
		changes["badge_id"] = nil
		if badge := strings.TrimSpace(*req.BadgeID); badge != "" {
			changes["badge_id"] = badge
		}
	}
	if req.AllowedWarehouseIDs != nil {
		changes["allowed_warehouse_ids"] = cleanIDList(*req.AllowedWarehouseIDs)
	}
	if req.AllowedRegisterIDs != nil {
		changes["allowed_register_ids"] = cleanIDList(*req.AllowedRegisterIDs)
	}
	newRole, err := s.tillRoleChange(ctx, resolved, employee, account, req.POSRole)
	if err != nil {
		return nil, err
	}
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if newRole != "" {
			posRole, accountRole, _ := normalizePOSStaffRole(newRole)
			changes["pos_role"] = posRole
			if err := s.roles.EnsureUserRole(txCtx, account.ID, accountRole, resolved.TenantID, resolved.CompanyID); err != nil {
				return err
			}
		}
		if len(changes) == 0 {
			return nil
		}
		employee, err = s.crud.Update(txCtx, "Employee", strings.TrimSpace(req.EmployeeID), changes)
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(changes) > 0 {
		s.audit.Write(ctx, "Employee", strings.TrimSpace(req.EmployeeID), "pos_staff.updated", changes)
	}
	return &types.CreatePosStaffResponse{
		EmployeeID: strings.TrimSpace(req.EmployeeID),
		UserID:     account.ID,
		FullName:   strings.TrimSpace(conv.AsString(employee["full_name"])),
		POSRole:    strings.TrimSpace(conv.AsString(employee["pos_role"])),
		BadgeID:    strings.TrimSpace(conv.AsString(employee["badge_id"])),
		PosOnly:    account.PosOnly,
	}, nil
}

// tillRoleChange is the role to move the person to, "" when it stays.
func (s *Service) tillRoleChange(ctx context.Context, resolved tenant.ResolvedScope, employee map[string]any, account *types.User, sent *string) (string, error) {
	if sent == nil {
		return "", nil
	}
	posRole, accountRole, ok := normalizePOSStaffRole(*sent)
	if !ok {
		return "", apperr.Validation("pos_role must be cashier, supervisor, manager, or pos_admin")
	}
	if strings.EqualFold(posRole, strings.TrimSpace(conv.AsString(employee["pos_role"]))) {
		return "", nil
	}
	if !account.PosOnly {
		role, err := s.tillRoleInCompany(ctx, resolved.Scope, account)
		if err != nil {
			return "", err
		}
		return "", errRoleFromAccount(role)
	}
	if !rolelevel.CanAssign(tenant.PolicyRole(access.GrantingRole(ctx)), accountRole) {
		return "", types.ErrCannotAssignRole
	}
	return posRole, nil
}

// RemovePosStaff takes away a person's till sign-in: their PIN, badge and
// restrictions, and the account of somebody who had one only for the till.
// They stay on the staff list, and what they sold keeps their name.
func (s *Service) RemovePosStaff(ctx context.Context, req types.RemovePosStaffRequest) error {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return err
	}
	_, account, err := s.tillPerson(ctx, resolved.Scope, req.EmployeeID)
	if err != nil {
		return err
	}
	employeeID := strings.TrimSpace(req.EmployeeID)
	cleared := map[string]any{
		"pos_role": nil, "pos_pin_hash": nil, "pos_pin_fingerprint": nil, "badge_id": nil,
		"allowed_warehouse_ids": []string{}, "allowed_register_ids": []string{},
	}
	if account != nil && !account.PosOnly {
		role, err := s.tillRoleInCompany(ctx, resolved.Scope, account)
		if err != nil {
			return err
		}
		if identity.RoleWorksTill(role) {
			delete(cleared, "pos_role")
		}
	}
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		if account != nil && account.PosOnly {
			if err := s.DeleteUser(txCtx, account.ID); err != nil {
				return err
			}
		}
		_, err := s.crud.Update(txCtx, "Employee", employeeID, cleared)
		return err
	})
	if err != nil {
		return err
	}
	s.audit.Write(ctx, "Employee", employeeID, "pos_staff.removed", nil)
	return nil
}
