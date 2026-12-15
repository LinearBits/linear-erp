package users

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// loginStatusForEmployment is the account status an employment status calls
// for: a leaver, an inactive or an on-leave employee does not sign in.
func loginStatusForEmployment(employmentStatus string) string {
	switch employmentStatus {
	case "terminated", "resigned", "on_leave", "inactive":
		return "inactive"
	}
	return "active"
}

// SyncEmployeeLoginStatus carries an employee's new employment status onto the
// user account linked to the employee. HR calls it, inside the employee save's
// transaction, whenever the status moves (the Employees page, the API, a
// workflow step), so a terminated employee's login never stays open.
//
// Only an active login is deactivated and only an inactive one reactivated: a
// locked or suspended account keeps that status. Changing the login is held to
// the same rule as updateUser: employee:edit alone must not lock out (or bring
// back) an account that outranks the caller.
func (s *Service) SyncEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error {
	employeeID = strings.TrimSpace(employeeID)
	status, ok := entitypolicy.NormalizeEmploymentStatus(employmentStatus)
	if employeeID == "" || !ok {
		return nil
	}
	linkedUser, err := s.userRepo.FindByEmployeeID(ctx, employeeID)
	if errors.Is(err, types.ErrUserNotFound) || (err == nil && linkedUser == nil) {
		return nil
	}
	if err != nil {
		return err
	}

	loginStatus := linkedUser.Status
	switch target := loginStatusForEmployment(status); {
	case target == "inactive" && linkedUser.Status == "active":
		loginStatus = "inactive"
	case target == "active" && linkedUser.Status == "inactive":
		loginStatus = "active"
	}
	if loginStatus == linkedUser.Status {
		return nil
	}
	scope, scopeErr := access.UserManageableInScope(ctx, linkedUser)
	if scopeErr != nil {
		return scopeErr
	}
	// The same rules as changing the account's status under Users: not one's
	// own (an owner who marked their own employee record "on leave" lost the
	// sign-in, and with it the workspace's only admin), not the last admin,
	// and never for an account that outranks the caller. (An equal rank is
	// allowed here, unlike under Users: an HR officer ends the employment of
	// a colleague of the same rank, and the sign-in follows the employment.)
	if strings.TrimSpace(linkedUser.ID) == strings.TrimSpace(scope.UserID) && strings.TrimSpace(scope.UserID) != "" {
		return apperr.Validation("this employment status would close your own sign-in; ask another administrator to change it").
			WithDetails(map[string]any{"field": "employment_status", "reason": "own_account"})
	}
	if err := s.assertCanManageUser(ctx, scope, linkedUser, false); err != nil {
		return err
	}
	if err := s.checkStatusChange(ctx, scope, linkedUser, loginStatus); err != nil {
		return err
	}
	deactivated := loginStatus == "inactive" && linkedUser.Status != "inactive"
	linkedUser.Status = loginStatus
	if err := s.userRepo.Update(ctx, linkedUser); err != nil {
		return apperr.Internal("carry the employment status onto the linked user account", err)
	}
	if deactivated {
		s.revokeLinkedUserSessions(ctx, linkedUser.ID, employeeID)
	}
	return nil
}

// revokeLinkedUserSessions signs a deactivated login out everywhere: its
// access tokens stop working on the next request instead of at expiry.
// Best-effort; a refresh is refused by the inactive status regardless.
func (s *Service) revokeLinkedUserSessions(ctx context.Context, userID, employeeID string) {
	if err := s.jwtMgr.RevokeUserTokens(ctx, userID); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.employee_status.revoke_user_tokens_failed",
			slog.String("user_id", userID),
			slog.String("employee_id", employeeID),
			logging.ErrorAttr(err),
		)
	}
	if err := s.refreshStore.RevokeUser(ctx, userID); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.employee_status.revoke_refresh_failed",
			slog.String("user_id", userID),
			slog.String("employee_id", employeeID),
			logging.ErrorAttr(err),
		)
	}
}
