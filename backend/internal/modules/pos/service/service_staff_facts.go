package service

import (
	"context"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// tillStaffFacts is what the till needs to know about the company's staff, by
// employee id: whether a PIN is set and where they may work. HR keeps the hash
// out of every employee it hands out and answers for the till through its own
// port; without HR nobody signs in with a PIN.
func (s *DefaultService) tillStaffFacts(ctx context.Context, tenantID, companyID string) (map[string]plugincaps.TillStaffRecord, error) {
	port, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.HRTillStaffCapability)
	if err != nil || !ok {
		return nil, err
	}
	staff, err := port.TillStaff(ctx, plugincaps.TillStaffQuery{TenantID: tenantID, CompanyID: companyID})
	if err != nil {
		return nil, err
	}
	out := make(map[string]plugincaps.TillStaffRecord, len(staff))
	for _, r := range staff {
		out[r.ID] = r
	}
	return out, nil
}

func nonNil(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}

// fillAccountPosRoles gives staff the role they work the till with, as the PIN
// sign-in tier does: the strongest one their account holds in the company that
// works a till. It also lists every role they hold there. The HR
// record's own role is a copy made when they joined, so it only stands in for
// an account without one; next to an account role that works no till it lets
// the person in as a cashier. It also marks the accounts made for the till
// only. A lookup failure leaves the stored role.
func (s *DefaultService) fillAccountPosRoles(ctx context.Context, companyID string, staff []types.Employee) {
	var users plugincaps.UserLookupPort
	for i := range staff {
		if staff[i].UserID == "" {
			continue
		}
		if users == nil {
			resolved, err := s.userRoles.Resolve(ctx)
			if err != nil {
				_ = s.LogInfraError(ctx, "users.role_lookup", err)
				return
			}
			users = resolved
		}
		if account, err := users.FindByID(ctx, staff[i].UserID); err == nil {
			staff[i].TillOnly = conv.ToBool(account["pos_only"])
		}
		held, err := users.GetRolesForCompany(ctx, staff[i].UserID, companyID)
		if err != nil {
			_ = s.LogInfraError(ctx, "users.role_for_company", err)
			continue
		}
		staff[i].Roles = held
		tillRole := slices.IndexFunc(held, func(r plugincaps.CompanyRole) bool { return isPosTerminalStaffRole(r.RoleType) })
		switch {
		case tillRole >= 0:
			staff[i].POSRole = strings.ToLower(strings.TrimSpace(held[tillRole].RoleType))
		case len(held) > 0 && isPosTerminalStaffRole(staff[i].POSRole):
			staff[i].POSRole = "cashier"
		}
	}
}

// fillPINLocks says who is locked out after wrong PINs. Best effort: the list
// is still useful without it.
func (s *DefaultService) fillPINLocks(ctx context.Context, tenantID string, staff []types.Employee) {
	locks, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.POSPinLocksCapability)
	if err != nil || !ok {
		return
	}
	ids := make([]string, 0, len(staff))
	for i := range staff {
		if staff[i].UserID != "" {
			ids = append(ids, staff[i].UserID)
		}
	}
	until, err := locks.PINLocks(ctx, tenantID, ids)
	if err != nil {
		_ = s.LogInfraError(ctx, "users.pin_locks", err)
		return
	}
	for i := range staff {
		if t, locked := until[staff[i].UserID]; locked {
			staff[i].PINLockedUntil = &t
		}
	}
}
