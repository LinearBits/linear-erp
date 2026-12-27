package users

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	"github.com/LinearBits/linear-erp/internal/modules/auth/authevents"
	"github.com/LinearBits/linear-erp/internal/modules/auth/credentials"
	"github.com/LinearBits/linear-erp/internal/modules/auth/preferences"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/rolelevel"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

func (s *Service) UpdateCurrentUser(
	ctx context.Context,
	userID string,
	req types.UpdateCurrentUserRequest,
) (*types.User, error) {
	ctx = logging.WithOperation(ctx, "auth", "UpdateCurrentUser")
	user, err := s.userRepo.FindByIDForAuth(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return nil, apperr.NotFoundMsg("user not found")
		}
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.user.update_me_find_failed", "auth.service", "find_by_id_for_auth", err,
		)
	}

	if req.FirstTimeExperienceDismissed != nil {
		user.FirstTimeExperienceDismissed = req.FirstTimeExperienceDismissed
	}
	if req.OnboardingCompleted != nil {
		user.OnboardingCompleted = req.OnboardingCompleted
	}
	if req.OnboardingSkipped != nil {
		user.OnboardingSkipped = req.OnboardingSkipped
	}
	if req.OnboardingChecklistDismissed != nil {
		user.OnboardingChecklistDismissed = req.OnboardingChecklistDismissed
	}

	if req.SecuritySettings != nil {
		merged, err := s.mfa.MergeClientSettings(ctx, user, req.SecuritySettings)
		if err != nil {
			return nil, err
		}
		req.SecuritySettings = merged
	}
	patch := preferences.PatchFromRequest(req)
	if err := s.prefs.Sync(ctx, user, patch); err != nil {
		return nil, err
	}

	if err := s.userRepo.UpdateMeProfile(ctx, user.ID, user.FullName, req.FirstTimeExperienceDismissed, req.OnboardingCompleted, req.OnboardingSkipped, req.OnboardingChecklistDismissed); err != nil {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.user.update_me_failed", "auth.service", "update_me_profile", err,
		)
	}
	s.prefs.Hydrate(ctx, user)
	user.UpdatedAt = time.Now()
	return user, nil
}

func (s *Service) UpdateUser(
	ctx context.Context,
	userID string,
	req types.UpdateUserRequest,
) (*types.User, error) {
	ctx = logging.WithOperation(ctx, "auth", "UpdateUser")
	if userID == "" {
		userID = req.UserID
	}
	if userID == "" {
		return nil, apperr.Validation("user_id is required")
	}
	req.Email = normalizeEmail(req.Email)
	// Delete is a real delete (DeleteUser): a "deleted" status would skip its
	// self and last-admin guards and keep the email taken.
	if isDeletedStatus(req.Status) {
		return nil, apperr.Validation(`a user cannot be given the status "deleted"; use Delete user instead`)
	}

	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		// An id of another workspace is not found here either: a 404, not a
		// server error.
		if errors.Is(err, types.ErrUserNotFound) {
			return nil, apperr.NotFound("user", userID)
		}
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.user.update_find_failed", "auth.service", "find_by_id", err,
		)
	}

	resolvedScope, err := access.UserManageableInScope(ctx, user)
	if err != nil {
		return nil, err
	}
	emailChange := req.Email != "" && !strings.EqualFold(req.Email, user.Email)
	// Closing or reopening an account and re-linking it to another employee
	// record decide who can sign in and as whom: like a password or email
	// change they need a strictly higher rank, so two admins of one company
	// cannot shut each other out.
	statusChange := strings.TrimSpace(req.Status) != "" && !strings.EqualFold(strings.TrimSpace(req.Status), strings.TrimSpace(user.Status))
	linkChange := req.EmployeeID != nil && strings.TrimSpace(*req.EmployeeID) != strings.TrimSpace(user.EmployeeID)
	credentialChange := req.Password != "" || emailChange || statusChange || linkChange
	if err := s.assertCanManageUser(ctx, resolvedScope, user, credentialChange); err != nil {
		return nil, err
	}
	if err := s.checkStatusChange(ctx, resolvedScope, user, req.Status); err != nil {
		return nil, err
	}
	if self := strings.TrimSpace(user.ID) == strings.TrimSpace(resolvedScope.UserID); self {
		// A session alone must not take over the account it is signed in to:
		// the own password changes with the current one (changePassword), and
		// the own sign-in email only with the current password.
		if req.Password != "" {
			return nil, apperr.Validation("change your own password under Security; it asks for your current password").
				WithDetails(map[string]any{"field": "password", "reason": "use_change_password"})
		}
		if req.EmployeeID != nil && strings.TrimSpace(*req.EmployeeID) != strings.TrimSpace(user.EmployeeID) &&
			!resolvedScope.IsPlatformSuperUser() && !tenant.IsPlatformAdminRole(resolvedScope.Role) {
			// Linking to another employee record would take over its till role
			// and badge; an administrator links employees.
			return nil, apperr.Forbidden("ask an administrator to change which employee record your account is linked to")
		}
		if emailChange {
			if strings.TrimSpace(req.CurrentPassword) == "" {
				return nil, apperr.Validation("enter your current password to change your sign-in email").
					WithDetails(map[string]any{"field": "current_password", "reason": "current_password_required"})
			}
			if err := s.verifier.VerifyAccountPassword(ctx, user.Email, req.CurrentPassword); err != nil {
				if apperr.HTTPStatus(err) == 429 {
					return nil, err
				}
				return nil, apperr.Validation("current password is incorrect").
					WithDetails(map[string]any{"field": "current_password", "reason": "invalid_current_password"})
			}
		}
	}
	// "none" is the employee editor's "No Access": it names no role to grant.
	// This save does not take a role away, so it stands only for a user who
	// holds none.
	if types.IsNoRole(req.Role) || types.IsNoRole(req.RoleType) {
		held, err := s.heldRoleType(ctx, resolvedScope, user)
		if err != nil {
			return nil, err
		}
		if held != "" {
			return nil, apperr.Validation(`this user holds the role "` + held + `": revoke it under Users & Roles or deactivate the user ("No Access" does not remove it)`)
		}
		req.Role, req.RoleType = types.NamedRole(req.Role), types.NamedRole(req.RoleType)
	}
	// A caller that is not tenant-wide grants in its own company, where
	// assertCanManageUser placed the target; the target's default company
	// may be another one, and a grant there is refused.
	roleCompanyID := user.DefaultCompanyID
	if cid := strings.TrimSpace(resolvedScope.CompanyID); cid != "" &&
		!tenant.IsTenantAdminRole(resolvedScope.Role) && !resolvedScope.IsSetupAdmin() {
		roleCompanyID = cid
	}
	// The editors re-send the role the user already holds on every save; only
	// a change is an assignment, so a peer's profile can still be saved.
	roleHeld := req.Role != "" && s.holdsRole(ctx, resolvedScope, user, req.Role, roleCompanyID)
	// Nobody changes their own role: up is an escalation, and down can leave
	// a company without an administrator. Another administrator does it.
	if req.Role != "" && !roleHeld && strings.TrimSpace(user.ID) == strings.TrimSpace(resolvedScope.UserID) &&
		!resolvedScope.IsPlatformSuperUser() && !tenant.IsPlatformAdminRole(resolvedScope.Role) {
		return nil, apperr.Forbidden("you cannot change your own role; ask another administrator")
	}
	if roleType := strings.TrimSpace(req.RoleType); roleType != "" && !strings.EqualFold(roleType, user.RoleType) &&
		!(roleHeld && strings.EqualFold(roleType, strings.TrimSpace(req.Role))) &&
		!rolelevel.CanAssign(access.GrantingRole(ctx), roleType) {
		return nil, apperr.Forbidden(types.ErrCannotAssignRole.Error())
	}
	// The employee editor re-sends the current pos_role on every save; only a
	// change is a role assignment. An empty pos_role ("No POS Access") grants
	// nothing, as in the HR employee save.
	if posRole := sentPOSRole(req); posRole != "" &&
		!strings.EqualFold(posRole, s.currentEmployeePOSRole(ctx, user.EmployeeID)) &&
		!rolelevel.CanAssign(access.GrantingRole(ctx), posRole) {
		return nil, apperr.Forbidden(types.ErrCannotAssignRole.Error())
	}

	prevEmployeeID := strings.TrimSpace(user.EmployeeID)
	// The account fields as stored: only what this save changes is carried
	// onto the linked employee, so HR's own edits are never overwritten.
	before := *user
	// The grant is written with the account row below, in one transaction: a
	// save refused later (email taken, weak password, employee already linked)
	// must not leave the new role behind.
	grantRole := req.Role != "" && !roleHeld
	if grantRole && !rolelevel.CanAssign(access.GrantingRole(ctx), req.Role) {
		return nil, apperr.Forbidden(types.ErrCannotAssignRole.Error())
	}

	emailChanged := false
	previousEmail := user.Email
	if req.Email != "" && req.Email != user.Email {
		if err := validation.Email("email", req.Email); err != nil {
			return nil, err
		}
		if _, err := s.userRepo.FindByEmail(ctx, req.Email); err == nil {
			return nil, types.ErrEmailTaken
		} else if !errors.Is(err, types.ErrUserNotFound) {
			return nil, logging.LogInfraErrorAndReturn(
				ctx, "auth.user.email_uniqueness_check_failed", "auth.service", "find_by_email", err,
			)
		}
		user.Email = req.Email
		emailChanged = !strings.EqualFold(previousEmail, req.Email)
		if emailChanged && strings.TrimSpace(user.ID) != strings.TrimSpace(resolvedScope.UserID) {
			// The new address has not been proven by its owner: require
			// verification before it can be used to sign in or reset the password.
			unverified := false
			user.IsVerified = &unverified
		}
	}
	if req.FullName != "" {
		user.FullName = req.FullName
	}
	if req.EmployeeID != nil {
		user.EmployeeID = strings.TrimSpace(*req.EmployeeID)
	}
	if req.CustomerID != "" {
		user.CustomerID = req.CustomerID
	}
	if req.Mobile != "" {
		user.Mobile = req.Mobile
	}
	if req.Position != "" {
		user.Position = req.Position
	}
	if req.AvatarURL != "" {
		user.AvatarURL = req.AvatarURL
	}
	if req.DepartmentName != "" {
		user.DepartmentName = req.DepartmentName
	}
	if req.EmployeeNumber != "" {
		user.EmployeeNumber = req.EmployeeNumber
	}
	if req.BadgeID != "" {
		user.BadgeID = req.BadgeID
	}
	if req.Barcode != "" {
		user.Barcode = req.Barcode
	}
	if req.RoleType != "" {
		user.RoleType = req.RoleType
	}
	if req.HireDate != "" {
		parsed, parseErr := conv.ParseDate(req.HireDate)
		if parseErr != nil {
			return nil, apperr.Validation("the hire date must be a date like 2026-03-31").WithDetails(map[string]any{"field": "hire_date"})
		}
		user.HireDate = &parsed
	}
	if req.Status != "" {
		user.Status = req.Status
	}
	if req.IsSystemUser != nil {
		v := *req.IsSystemUser
		user.IsService = &v
	}
	if req.Password != "" {
		if err := validation.PasswordStrength(req.Password); err != nil {
			return nil, err
		}
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(req.Password), credentials.HashCost)
		if hashErr != nil {
			return nil, logging.LogInfraErrorAndReturn(
				ctx, "auth.user.hash_password_failed", "auth.service", "hash_password", hashErr,
			)
		}
		user.PasswordHash = string(hash)
	}
	if nextEmployeeID := strings.TrimSpace(user.EmployeeID); nextEmployeeID != "" && nextEmployeeID != prevEmployeeID {
		if err := s.employeeLinkAvailable(ctx, nextEmployeeID, user.ID); err != nil {
			return nil, err
		}
	}

	failedStep := "update_user"
	if err := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// Reopening an account, like giving one a role, takes a place of the plan.
		if err := entitlements.AdmitPeople(txCtx, user.TenantID, func() error {
			if grantRole {
				if err := s.roles.EnsureUserRole(txCtx, userID, req.Role, user.TenantID, roleCompanyID); err != nil {
					failedStep = "ensure_user_role"
					return err
				}
			}
			if err := s.userRepo.Update(txCtx, user); err != nil {
				return err
			}
			if user.Status == before.Status {
				return nil
			}
			return s.userRepo.UpdateStatus(txCtx, user)
		}); err != nil {
			return err
		}
		// The employee link moves with the account in one commit: a link
		// left half-done named the wrong person on the till and on payslips.
		if next := strings.TrimSpace(user.EmployeeID); next != prevEmployeeID {
			if prevEmployeeID != "" {
				if err := s.syncEmployeeUserLink(txCtx, prevEmployeeID, "", user.ID); err != nil {
					failedStep = "employee_user_unlink"
					return err
				}
			}
			if next != "" {
				if err := s.syncEmployeeUserLink(txCtx, next, user.ID, ""); err != nil {
					failedStep = "employee_user_link"
					return err
				}
			}
		}
		if req.Password != "" {
			if err := s.userRepo.UpdatePassword(txCtx, user); err != nil {
				failedStep = "update_password"
				return err
			}
		}
		return nil
	}); err != nil {
		if pgerr.IsUniqueViolationOf(err, "users_email") || pgerr.IsUniqueViolationOf(err, "users_email_key") {
			return nil, types.ErrEmailTaken
		}
		if errors.Is(err, types.ErrEmployeeLinkConflict) || apperr.IsClientStatus(err) {
			return nil, err
		}
		event := map[string]string{
			"ensure_user_role": "auth.user.update_role_failed", "update_password": "auth.user.update_password_failed",
		}[failedStep]
		if event == "" {
			event = "auth.user.update_failed"
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, event, "auth.service", failedStep, err)
	}
	if !strings.EqualFold(strings.TrimSpace(before.Status), strings.TrimSpace(user.Status)) {
		s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "user_status_changed", map[string]any{
			"previous_status": before.Status,
			"status":          user.Status,
		})
		if err := s.outbox.PublishEventTx(ctx, events.UserStatusChanged, user.TenantID, user.DefaultCompanyID, user.ID, map[string]any{
			"previous_status": before.Status,
			"status":          user.Status,
			"email":           user.Email,
		}); err != nil {
			authevents.LogFailure(ctx, "auth.event.enqueue_failed", err,
				slog.String(logging.FieldFailureLocation, "auth.service.UpdateUser"),
				slog.String("event_type", string(events.UserStatusChanged)),
			)
		}
	}
	if req.Password != "" || emailChanged || types.StatusBlocksAuthentication(user.Status) {
		if err := s.sessions.RevokeAllUserCredentials(ctx, userID); err != nil {
			return nil, err
		}
	}
	// A reset link already sent (to the previous address, after an email
	// change) must not override the password set here.
	if (req.Password != "" || emailChanged) && s.verifier != nil {
		if err := s.verifier.RevokePasswordResetLinks(ctx, userID); err != nil {
			return nil, err
		}
	}
	if req.Password != "" {
		s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "password_set_by_admin", nil)
	}
	if emailChanged {
		s.notifyLoginEmailChanged(ctx, user, previousEmail)
	}
	newEmployeeID := strings.TrimSpace(user.EmployeeID)
	if newEmployeeID != prevEmployeeID {
		// Tokens carry the employee: one signed before the change would keep
		// showing the previous record's payslips and till sessions.
		s.revokeAccessTokens(ctx, user.ID, newEmployeeID)
	}
	if newEmployeeID != "" {
		// Linking copies nothing: the employee keeps HR's data.
		if newEmployeeID == prevEmployeeID {
			s.syncEmployeeProfile(ctx, newEmployeeID, &before, user)
		}
		// Sync pos_role to the employee record when the caller explicitly provides it.
		// pos_role on the Employee table is the authoritative field for POS terminal access;
		// an empty one is stored as none: the employee is no longer till staff.
		if req.PosRole != nil {
			posRole := sentPOSRole(req)
			var stored any
			if posRole != "" {
				stored = posRole
			}
			if _, err := s.crud.Update(ctx, "Employee", newEmployeeID, map[string]any{
				"pos_role": stored,
			}); err != nil {
				s.logBestEffortSyncFailure(ctx, "employee_pos_role_sync", newEmployeeID, posRole, err)
			}
		}
	}
	newCustomerID := strings.TrimSpace(user.CustomerID)
	if newCustomerID != "" {
		if err := s.syncCustomerUserLink(ctx, newCustomerID, user.ID); err != nil {
			s.logBestEffortSyncFailure(ctx, "customer_user_link", newCustomerID, user.ID, err)
		}
	}
	if newEmployeeID != "" {
		s.syncEmployeeStatus(ctx, newEmployeeID, req.Status)
	}
	return user, nil
}

// notifyLoginEmailChanged tells the previous address that the sign-in email was
// changed and sends a verification link to the new one (the account cannot
// sign in with it until verified). Best-effort: delivery failures are logged.
func (s *Service) notifyLoginEmailChanged(ctx context.Context, user *types.User, previousEmail string) {
	if user == nil {
		return
	}
	if s.email != nil && s.email.Available() && strings.TrimSpace(previousEmail) != "" {
		if err := s.email.SendNotification(ctx, previousEmail, platformemail.NotificationData{
			Title:   "Your sign-in email was changed",
			Message: "The sign-in email for your account was changed by an administrator. If you did not expect this, contact your administrator immediately.",
		}); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "auth.user.email_change_notice_failed", logging.ErrorAttr(err))
		}
	}
	if user.IsVerified != nil && !*user.IsVerified {
		if err := s.verifier.SendEmailVerification(ctx, user.ID); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "auth.user.email_change_verification_failed", logging.ErrorAttr(err))
		}
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", user.ID, "email_changed", nil)
}
