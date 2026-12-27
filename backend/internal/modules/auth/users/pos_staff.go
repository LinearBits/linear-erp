package users

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func normalizePOSStaffRole(raw string) (posRole, accountRole string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "cashier":
		return "cashier", "cashier", true
	case "supervisor":
		return "supervisor", "supervisor", true
	case "manager":
		return "manager", "manager", true
	case "pos_admin":
		return "pos_admin", "company_admin", true
	default:
		return "", "", false
	}
}

func cleanIDList(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// CreatePosStaff gives somebody a sign-in for the till only: a new person, or
// (EmployeeID set) one who is already on the staff list. It creates a pos_only
// account with the matching company role and links it to their employee record,
// with optional location and register restrictions. setPIN stores the PIN in the
// same transaction, so a refused PIN (one already in use, say) leaves no
// account behind.
func (s *Service) CreatePosStaff(
	ctx context.Context,
	req types.CreatePosStaffRequest,
	setPIN func(ctx context.Context, employeeID string) error,
) (*types.CreatePosStaffResponse, error) {
	posRole, accountRole, ok := normalizePOSStaffRole(req.POSRole)
	if !ok {
		return nil, apperr.Validation("pos_role must be cashier, supervisor, manager, or pos_admin")
	}
	resolved, err := tenant.ResolveScope(ctx, "", strings.TrimSpace(req.CompanyID))
	if err != nil {
		return nil, err
	}
	// pos_admin has no rank of its own: the account role it maps to is checked.
	if !rolelevel.CanAssign(tenant.PolicyRole(access.GrantingRole(ctx)), accountRole) {
		return nil, types.ErrCannotAssignRole
	}
	tenantID := strings.TrimSpace(resolved.TenantID)
	companyID := strings.TrimSpace(resolved.CompanyID)
	if tenantID == "" || companyID == "" {
		return nil, apperr.Validation("company_id is required to create POS staff")
	}
	if err := s.validateNewUserCompany(ctx, tenantID, companyID); err != nil {
		return nil, err
	}

	out := &types.CreatePosStaffResponse{
		EmployeeID:          strings.TrimSpace(req.EmployeeID),
		FullName:            strings.TrimSpace(req.FullName),
		POSRole:             posRole,
		BadgeID:             strings.TrimSpace(req.BadgeID),
		AllowedWarehouseIDs: cleanIDList(req.AllowedWarehouseIDs),
		AllowedRegisterIDs:  cleanIDList(req.AllowedRegisterIDs),
	}
	tillAccess := map[string]any{
		"pos_role":              posRole,
		"allowed_warehouse_ids": out.AllowedWarehouseIDs,
		"allowed_register_ids":  out.AllowedRegisterIDs,
	}
	if out.BadgeID != "" {
		tillAccess["badge_id"] = out.BadgeID
	}

	var member *types.User
	if out.EmployeeID != "" {
		employee, account, err := s.tillPerson(ctx, resolved.Scope, out.EmployeeID)
		if err != nil {
			return nil, err
		}
		if !identity.EmployeeWorksTill(ctx, s.crud, employee, time.Now()) {
			return nil, apperr.Validation("this person is not working here now, so they cannot be given till access").
				WithDetails(map[string]any{"field": "employee_id"})
		}
		out.FullName, member = strings.TrimSpace(conv.AsString(employee["full_name"])), account
	}
	if out.FullName == "" {
		return nil, apperr.Validation("full_name is required")
	}
	if member != nil {
		if err := s.admitMember(ctx, resolved.Scope, member, posRole, tillAccess); err != nil {
			return nil, err
		}
	}

	employeeID := out.EmployeeID
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		out.EmployeeID = employeeID
		if member == nil {
			account, err := s.createTillAccount(txCtx, tenantID, companyID, accountRole, out)
			if err != nil {
				return err
			}
			out.UserID, out.PosOnly = account.ID, true
			tillAccess["user_id"] = account.ID
			if err := s.saveTillEmployee(txCtx, companyID, out, tillAccess); err != nil {
				return err
			}
			if out.EmployeeID != "" {
				account.EmployeeID = out.EmployeeID
				if err := s.userRepo.Update(txCtx, account); err != nil {
					return apperr.Internal("link POS staff employee", err)
				}
			}
		} else {
			out.UserID, out.PosOnly = member.ID, member.PosOnly
			if _, err := s.changeEmployee(txCtx, out.EmployeeID, tillAccess); err != nil {
				return err
			}
		}
		return setPIN(txCtx, out.EmployeeID)
	})
	if err != nil {
		return nil, err
	}
	s.audit.Write(ctx, "Employee", out.EmployeeID, "pos_staff.added", map[string]any{"pos_role": posRole, "user_id": out.UserID})
	return out, nil
}

func (s *Service) createTillAccount(ctx context.Context, tenantID, companyID, accountRole string, staff *types.CreatePosStaffResponse) (*types.User, error) {
	userID := uuid.NewString()
	user := &types.User{
		ID:               userID,
		TenantID:         tenantID,
		DefaultTenantID:  tenantID,
		DefaultCompanyID: companyID,
		Email:            "pos-" + strings.ReplaceAll(userID, "-", "")[:12] + "@pos.local",
		FullName:         staff.FullName,
		BadgeID:          staff.BadgeID,
		Status:           "active",
		PosOnly:          true,
	}
	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, apperr.Internal("create POS staff account", err)
	}
	// Not user.created: a workflow on that writes to the new user, and a till
	// account's address reaches nobody.
	if err := crud.PublishCreated(accountScope(ctx, user), "User", userID, accountRecord(user)); err != nil {
		return nil, err
	}
	if err := s.roles.EnsureUserRole(ctx, userID, accountRole, tenantID, companyID); err != nil {
		return nil, apperr.Wrap("assign POS staff role", err)
	}
	return user, nil
}

// saveTillEmployee links the new account to the person's employee record, or
// creates the record of somebody new and sets staff.EmployeeID.
func (s *Service) saveTillEmployee(ctx context.Context, companyID string, staff *types.CreatePosStaffResponse, access map[string]any) error {
	if staff.EmployeeID != "" {
		_, err := s.changeEmployee(ctx, staff.EmployeeID, access)
		return err
	}
	payload := map[string]any{
		"company_id": companyID, "full_name": staff.FullName, "employment_status": "active",
	}
	for k, v := range access {
		payload[k] = v
	}
	created, err := authrepo.CreateEmployee(ctx, s.crud, payload)
	if err != nil {
		return err
	}
	staff.EmployeeID = strings.TrimSpace(conv.AsString(created["id"]))
	return authrepo.AnnounceHire(ctx, created)
}
