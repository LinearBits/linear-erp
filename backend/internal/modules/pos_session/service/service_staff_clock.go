package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// ClockStaff clocks the person whose PIN it is in or out at this till. It
// issues no session: the till stays locked.
func (s *service) ClockStaff(ctx context.Context, req types.StaffClockRequest, clientIP string) (*types.StaffClockResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.ClockStaff")
	defer span.End()
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action != "in" && action != "out" {
		return nil, apperr.Validation(`action must be "in" or "out"`)
	}
	who, err := s.identifyAtTill(ctx, req.CashierLoginRequest, clientIP, "staff_clock")
	if err != nil {
		return nil, err
	}
	device := who.device
	ctx = tenant.WithScope(who.ctx, tenant.Scope{
		TenantID: device.TenantID, CompanyID: device.CompanyID,
		UserID: who.userID, Role: pinToSessionRole(who.pin.RoleTier),
	})
	clock, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.HRTillClockCapability)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.clock.resolve_failed", "staff_clock", "resolve_till_clock", err)
	}
	if !ok {
		return nil, apperr.Forbidden("clocking in needs the HR app; it is off for this workspace")
	}
	clocked, err := clock.ClockAtTill(ctx, plugincaps.TillClock{
		EmployeeID: who.pin.EmployeeID, RegisterID: device.RegisterID, Action: action,
	})
	if err != nil {
		return nil, err
	}
	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:   device.TenantID,
		EventType:  repository.AuditEventStaffClock,
		DeviceID:   device.ID,
		RegisterID: device.RegisterID,
		CompanyID:  device.CompanyID,
		Actor:      who.userID,
		ClientIP:   clientIP,
		Meta:       map[string]any{"action": action, "badge_login": who.badge, "pin_only": who.pinOnly},
	})
	return &types.StaffClockResponse{
		UserID: who.userID, EmployeeID: who.pin.EmployeeID, Action: action,
		ClockIn: clocked.ClockIn, ClockOut: clocked.ClockOut,
	}, nil
}
