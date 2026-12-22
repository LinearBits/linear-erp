package service

import (
	"context"
	"log/slog"
	"strings"

	invtypes "github.com/LinearBits/linear-erp/internal/modules/invitations/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
)

// inviterCannotGrantReason is why an invitation whose inviter lost the right
// to send it cannot be used.
const inviterCannotGrantReason = "the person who invited you can no longer grant this role; ask for a new invitation"

// WithInviterAuthorization resolves an inviter's current role when their
// invitation is opened. Without it no invitation can be accepted.
func (s *DefaultService) WithInviterAuthorization(port plugincaps.AuthorizationPort) *DefaultService {
	s.inviters = port
	return s
}

// inviterMayStillGrant re-checks, when the invitation is used, the rules it
// was sent under: its inviter still holds a role in the company that may
// invite people and may give each of the invited roles. An inviter demoted or
// removed since cannot have an earlier invitation grant what they no longer
// could.
func (s *DefaultService) inviterMayStillGrant(ctx context.Context, inv *invtypes.Invitation) bool {
	return InviterMayStillGrant(ctx, s.inviters, s.userWrite, inv)
}

// InviterMayStillGrant is the inviter re-check for an accept outside this
// service (a LinearBits member accepting through the host), resolving the
// inviter through inviters.
func InviterMayStillGrant(
	ctx context.Context,
	inviters plugincaps.AuthorizationPort,
	users plugincaps.UserWritePort,
	inv *invtypes.Invitation,
) bool {
	refuse := func(why string) bool {
		logging.LogSecurityEvent(ctx, slog.LevelWarn, "invitations.inviter_cannot_grant", why,
			slog.String("invitation_id", inv.ID),
			slog.String("inviter_id", inv.InvitedBy),
			slog.String("role", inv.Role),
		)
		return false
	}
	inviter := strings.TrimSpace(inv.InvitedBy)
	if inviters == nil || inviter == "" {
		return refuse("inviter_unresolvable")
	}
	inviterCtx, err := plugincaps.ContextForUser(ctx, inviters, plugincaps.AuthorizeRequest{
		UserID:    inviter,
		TenantID:  inv.TenantID,
		CompanyID: inv.CompanyID,
	})
	if err != nil {
		return refuse("inviter_has_no_role")
	}
	if inviters.CheckPermission(plugincaps.WithSilentPermissionCheck(inviterCtx), "invitation", plugincaps.ActionCreate) != nil {
		return refuse("inviter_lacks_permission")
	}
	if _, err := checkRoles(inviterCtx, users, inv.CompanyID, inv.GivenRoles()); err != nil {
		if !apperr.IsClientStatus(err) {
			logging.LogInfraFailure(ctx, "invitations.inviter_check_failed", "invitations.InviterMayStillGrant", "check_roles", err)
		}
		return refuse("inviter_cannot_give_roles")
	}
	return true
}

// authorizeRevoke lets a caller revoke an invitation for roles they could
// invite with themselves. An invitation for an unranked role (an old default
// such as "member") can never be accepted, so anyone allowed to revoke may
// clear it.
func authorizeRevoke(ctx context.Context, inv *invtypes.Invitation) error {
	caller := authcore.AuthorityRole(ctx, "invitation", authcore.ActionDelete)
	for _, role := range inv.GivenRoles() {
		if rolelevel.AssignmentLevel(role.RoleType) < 999 && !rolelevel.CanAssign(caller, role.RoleType) {
			return apperr.Forbidden("cannot revoke an invitation for a role at or above your own")
		}
	}
	return nil
}
