package users

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func normalizePOSStaffRole(raw string) (posRole, accountRole string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "cashier":
		return "cashier", "cashier", true
	case "supervisor":
		return "supervisor", "manager", true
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

// CreatePosStaff creates a till-only POS staff member (Employee + pos_only User
// + company role assignment) with optional location/register restrictions. setPIN
// stores the new employee's PIN in the same transaction, so a refused PIN (one
// already in use, say) leaves no account behind.
func (s *Service) CreatePosStaff(
	ctx context.Context,
	req types.CreatePosStaffRequest,
	setPIN func(ctx context.Context, employeeID string) error,
) (*types.CreatePosStaffResponse, error) {
	fullName := strings.TrimSpace(req.FullName)
	if fullName == "" {
		return nil, apperr.Validation("full_name is required")
	}
	posRole, accountRole, ok := normalizePOSStaffRole(req.POSRole)
	if !ok {
		return nil, apperr.Validation("pos_role must be cashier, supervisor, manager, or pos_admin")
	}
	resolved, err := tenant.ResolveScope(ctx, "", strings.TrimSpace(req.CompanyID))
	if err != nil {
		return nil, err
	}
	// pos_admin has no rank of its own: the account role it maps to is checked.
	if !rolelevel.CanAssign(tenant.PolicyRole(resolved.Role), accountRole) {
		return nil, apperr.Forbidden(types.ErrCannotAssignRole.Error())
	}
	tenantID := strings.TrimSpace(resolved.TenantID)
	companyID := strings.TrimSpace(resolved.CompanyID)
	if tenantID == "" || companyID == "" {
		return nil, apperr.Validation("company_id is required to create POS staff")
	}
	if err := s.validateNewUserCompany(ctx, tenantID, companyID); err != nil {
		return nil, err
	}

	badgeID := strings.TrimSpace(req.BadgeID)
	allowedWarehouses := cleanIDList(req.AllowedWarehouseIDs)
	allowedRegisters := cleanIDList(req.AllowedRegisterIDs)
	userID := uuid.NewString()
	syntheticEmail := "pos-" + strings.ReplaceAll(userID, "-", "")[:12] + "@pos.local"

	var employeeID string
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		user := &types.User{
			ID:               userID,
			TenantID:         tenantID,
			DefaultTenantID:  tenantID,
			DefaultCompanyID: companyID,
			Email:            syntheticEmail,
			FullName:         fullName,
			BadgeID:          badgeID,
			Status:           "active",
			PosOnly:          true,
		}
		if err := s.userRepo.Create(txCtx, user); err != nil {
			return apperr.Internal("create POS staff account", err)
		}
		if err := s.roles.EnsureUserRole(txCtx, userID, accountRole, tenantID, companyID); err != nil {
			return apperr.Internal("assign POS staff role", err)
		}

		empPayload := map[string]any{
			"company_id":            companyID,
			"user_id":               userID,
			"full_name":             fullName,
			"pos_role":              posRole,
			"employment_status":     "active",
			"allowed_warehouse_ids": allowedWarehouses,
			"allowed_register_ids":  allowedRegisters,
		}
		if badgeID != "" {
			empPayload["badge_id"] = badgeID
		}
		createdEmp, err := s.crud.Create(txCtx, "Employee", empPayload)
		if err != nil {
			return err
		}
		employeeID = strings.TrimSpace(conv.AsString(createdEmp["id"]))
		if employeeID != "" {
			user.EmployeeID = employeeID
			if err := s.userRepo.Update(txCtx, user); err != nil {
				return apperr.Internal("link POS staff employee", err)
			}
		}
		return setPIN(txCtx, employeeID)
	})
	if err != nil {
		return nil, err
	}

	return &types.CreatePosStaffResponse{
		EmployeeID:          employeeID,
		UserID:              userID,
		FullName:            fullName,
		POSRole:             posRole,
		BadgeID:             badgeID,
		AllowedWarehouseIDs: allowedWarehouses,
		AllowedRegisterIDs:  allowedRegisters,
		PosOnly:             true,
	}, nil
}
