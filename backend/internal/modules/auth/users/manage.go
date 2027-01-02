package users

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/auditscope"
	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// DeleteUser deletes the account for good: the users row and what only it
// owns go, so the email can be signed up or invited again. Sales, audit and
// the employee record that name the user stay. A user cannot delete their own
// account, nor the workspace's last admin.
func (s *Service) DeleteUser(ctx context.Context, userID string) error {
	ctx = logging.WithOperation(ctx, "auth", "DeleteUser")
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return apperr.Validation("user_id is required")
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return apperr.NotFound("user", userID)
		}
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.user.delete_find_failed", "auth.service", "find_by_id", err,
		)
	}
	resolvedScope, err := access.UserManageableInScope(ctx, user)
	if err != nil {
		return err
	}
	if userID == strings.TrimSpace(resolvedScope.UserID) {
		return apperr.Validation("you cannot delete your own account")
	}
	if err := s.assertCanManageUser(ctx, resolvedScope, user, true); err != nil {
		return err
	}
	if err := s.assertNotLastAdmin(ctx, user); err != nil {
		return err
	}
	// Revoke first: a failure leaves the account in place, never a live
	// session for a deleted one.
	if err := s.sessions.RevokeAllUserCredentials(ctx, userID); err != nil {
		return err
	}
	if err := s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		// Before the users row goes: its delete clears employees.user_id.
		if err := s.clearEmployeeCredentials(txCtx, user); err != nil {
			return err
		}
		if err := s.userRepo.DeleteIdentity(txCtx, user); err != nil {
			return err
		}
		if strings.TrimSpace(user.TenantID) == "" {
			return nil
		}
		return crud.PublishDeleted(accountScope(txCtx, user), "User", user.ID, accountRecord(user))
	}); err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return apperr.NotFound("user", userID)
		}
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.user.delete_failed", "auth.service", "delete_identity", err,
		)
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "User", userID, "user.deleted", map[string]any{"email": user.Email})
	return nil
}

// clearEmployeeCredentials clears the POS PIN and badge of the employee
// records linked to the account being deleted (hr.accounts), in the deleting
// transaction. Without HR there are no employee records to clear.
func (s *Service) clearEmployeeCredentials(ctx context.Context, u *types.User) error {
	if s.hrAccounts == nil {
		return nil
	}
	hr, err := s.hrAccounts(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := hr.ClearAccountCredentials(ctx, strings.TrimSpace(u.TenantID), u.ID, u.EmployeeID); err != nil {
		return fmt.Errorf("clear employee credentials: %w", err)
	}
	return nil
}

// assertNotLastAdmin refuses to delete the only active admin of the user's
// workspace: nobody would be left to manage it.
func (s *Service) assertNotLastAdmin(ctx context.Context, user *types.User) error {
	tenantID := strings.TrimSpace(user.TenantID)
	if tenantID == "" {
		return nil
	}
	roleCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: tenant.FromContext(ctx).UserID, Role: tenant.FromContext(ctx).Role})
	identity, err := s.userRepo.GetResolvedRoleIdentity(roleCtx, user.ID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "auth.user.delete_role_failed", "auth.service", "get_resolved_role_identity", err)
	}
	admin, tenantWide := false, false
	for _, g := range identity.Grants() {
		admin = admin || isWorkspaceAdminRole(g.Role, g.BaseRoleType)
		// A workspace administrator is replaced only by another one: company
		// admins cannot manage the workspace's users, companies or roles.
		tenantWide = tenantWide || tenant.IsTenantAdminRole(g.Role) || tenant.IsTenantAdminRole(g.BaseRoleType)
	}
	if !admin {
		return nil
	}
	others, err := s.userRepo.HasOtherActiveAdmin(roleCtx, tenantID, user.ID, tenantWide)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "auth.user.delete_admin_check_failed", "auth.service", "has_other_active_admin", err)
	}
	if !others {
		return apperr.Conflict("this is the workspace's last admin; make someone else an admin before deleting this user")
	}
	return nil
}

// userStatuses are the account statuses an administrator may set.
var userStatuses = map[string]bool{
	"active": true, "inactive": true, "suspended": true, "pending": true, "invited": true,
	"locked": true, "disabled": true, "deactivated": true, "terminated": true, "banned": true,
}

// checkStatusChange refuses a status nobody reads, a change to one's own
// status (an admin could lock themselves out), and shutting the workspace's
// last admin out.
func (s *Service) checkStatusChange(ctx context.Context, scope tenant.Scope, user *types.User, next string) error {
	next = strings.ToLower(strings.TrimSpace(next))
	if next == "" || strings.EqualFold(next, strings.TrimSpace(user.Status)) {
		return nil
	}
	if !userStatuses[next] {
		return apperr.Validation(`unknown status "` + next + `"`).WithDetails(map[string]any{"field": "status"})
	}
	if strings.TrimSpace(user.ID) == strings.TrimSpace(scope.UserID) {
		return apperr.Validation("you cannot change your own account status")
	}
	if types.StatusBlocksAuthentication(next) {
		if err := s.assertNotLastAdmin(ctx, user); err != nil {
			if apperr.IsConflict(err) {
				return apperr.Conflict("this is the workspace's last admin; make someone else an admin before deactivating this user")
			}
			return err
		}
	}
	return nil
}

func isDeletedStatus(status string) bool {
	return strings.EqualFold(strings.TrimSpace(status), "deleted")
}

func isWorkspaceAdminRole(roles ...string) bool {
	for _, role := range roles {
		r := strings.ToLower(strings.TrimSpace(role))
		if r == "company_admin" || r == "tenant_admin" || r == "owner" || r == "admin" {
			return true
		}
	}
	return false
}

// AssertCanManageCredentials reports whether the caller may act on userID's
// sign-in (send a reset link, reset the authenticator): the account must be
// in the caller's workspace and company and rank strictly below the caller.
// The caller's own account passes.
func (s *Service) AssertCanManageCredentials(ctx context.Context, userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return apperr.Validation("user_id is required")
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return apperr.NotFound("user", userID)
		}
		return logging.LogInfraErrorAndReturn(ctx, "auth.user.manage_credentials_find_failed", "auth.service", "find_by_id", err)
	}
	resolvedScope, err := access.UserManageableInScope(ctx, user)
	if err != nil {
		return err
	}
	return s.assertCanManageUser(ctx, resolvedScope, user, true)
}

// ResetUserMFA turns off the authenticator of a user who lost it and its
// recovery codes, so they can sign in with their password and set up a new
// one. Only someone who may change the user's credentials may do it, never on
// their own account (their own goes through a code), and the user's sessions
// end: whoever held the account must sign in again.
func (s *Service) ResetUserMFA(ctx context.Context, userID string) error {
	ctx = logging.WithOperation(ctx, "auth", "ResetUserMFA")
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return apperr.Validation("user_id is required")
	}
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			return apperr.NotFound("user", userID)
		}
		return logging.LogInfraErrorAndReturn(ctx, "auth.user.mfa_reset_find_failed", "auth.service", "find_by_id", err)
	}
	resolvedScope, err := access.UserManageableInScope(ctx, user)
	if err != nil {
		return err
	}
	if userID == strings.TrimSpace(resolvedScope.UserID) {
		return apperr.Validation("turn off your own two-factor authentication in your security settings")
	}
	if err := s.assertCanManageUser(ctx, resolvedScope, user, true); err != nil {
		return err
	}
	if err := s.mfa.Reset(ctx, user); err != nil {
		return err
	}
	if err := s.sessions.RevokeAllUserCredentials(ctx, userID); err != nil {
		return err
	}
	s.audit.Write(auditscope.ContextForAudit(ctx, user), "Auth", userID, "mfa_reset_by_admin", map[string]any{"reset_by": resolvedScope.UserID})
	return nil
}

// assertCanManageUser stops a user editor from acting on an account that
// outranks them (e.g. a company manager resetting a tenant admin's password)
// or that belongs only to another company of the tenant. Credential changes
// (password, login email, delete) additionally require strictly higher rank.
// Self-management and platform operators are exempt.
func (s *Service) assertCanManageUser(ctx context.Context, scope tenant.Scope, target *types.User, credentialChange bool) error {
	// No caller identity means an internal (non-request) call.
	if target == nil || strings.TrimSpace(scope.UserID) == "" || strings.TrimSpace(target.ID) == strings.TrimSpace(scope.UserID) {
		return nil
	}
	if scope.IsPlatformSuperUser() || tenant.IsPlatformAdminRole(scope.Role) {
		return nil
	}
	callerRank := access.CallerRank(ctx)
	targetRank := 999
	targetTenantID := stringutil.FirstNonEmpty(scope.TenantID, target.TenantID)
	roleCtx := tenant.WithScope(ctx, tenant.Scope{TenantID: targetTenantID, UserID: scope.UserID, Role: scope.Role})
	identity, err := s.userRepo.GetResolvedRoleIdentity(roleCtx, target.ID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.user.manage_target_role_failed", "auth.service", "get_resolved_role_identity", err,
		)
	}
	for _, g := range identity.Grants() {
		targetRank = min(targetRank, access.RoleRank(g.Role, g.BaseRoleType))
	}
	if isPlatformAdminRoleType(target.RoleType) {
		targetRank = 0
	}
	if targetRank < callerRank || (credentialChange && targetRank == callerRank && targetRank < 999) {
		return apperr.Forbidden("only somebody with a higher role can change this account")
	}
	// Tenant-wide administrators manage every company; everyone else only
	// users who belong to their active company.
	if callerRank <= platformauth.AssignmentLevel("tenant_admin") {
		return nil
	}
	companyID := strings.TrimSpace(scope.CompanyID)
	if companyID == "" {
		return apperr.Forbidden("forbidden: company context required to manage users")
	}
	// The default company is only a home for an account with no role in the
	// tenant yet. Once the user holds a role anywhere, membership decides:
	// revoking a role leaves default_company_id behind, and trusting it would
	// let a company the user has left still reset their credentials.
	if identity == nil && strings.TrimSpace(target.DefaultCompanyID) == companyID {
		return nil
	}
	ok, err := s.userRepo.UserHasActiveRoleForCompany(roleCtx, target.ID, companyID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.user.manage_target_company_failed", "auth.service", "user_has_active_role_for_company", err,
		)
	}
	if !ok {
		return apperr.Forbidden("forbidden: user does not belong to your company")
	}
	return nil
}

// heldRoleType is the role the target holds in the caller's tenant, or "".
func (s *Service) heldRoleType(ctx context.Context, scope tenant.Scope, target *types.User) (string, error) {
	roleCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID: stringutil.FirstNonEmpty(scope.TenantID, target.TenantID), UserID: scope.UserID, Role: scope.Role,
	})
	identity, err := s.userRepo.GetResolvedRoleIdentity(roleCtx, target.ID)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(
			ctx, "auth.user.held_role_failed", "auth.service", "get_resolved_role_identity", err,
		)
	}
	if identity == nil {
		return "", nil
	}
	return strings.TrimSpace(identity.RoleType), nil
}

// holdsRole reports whether the target already holds role where a grant of
// it would land: tenant-wide for a tenant administrator role, else in
// companyID. Granting it again changes nothing.
func (s *Service) holdsRole(ctx context.Context, scope tenant.Scope, target *types.User, role, companyID string) bool {
	roleCtx := tenant.WithScope(ctx, tenant.Scope{
		TenantID: stringutil.FirstNonEmpty(scope.TenantID, target.TenantID), UserID: scope.UserID, Role: scope.Role,
	})
	lookup := func() (*authrepo.ResolvedRoleIdentity, error) {
		return s.userRepo.GetRoleForCompany(roleCtx, target.ID, companyID)
	}
	if tenant.IsTenantAdminRole(role) {
		lookup = func() (*authrepo.ResolvedRoleIdentity, error) {
			return s.userRepo.GetResolvedRoleIdentity(roleCtx, target.ID)
		}
	}
	identity, err := lookup()
	return err == nil && slices.ContainsFunc(identity.Grants(), func(g tenant.RoleGrant) bool {
		return strings.EqualFold(strings.TrimSpace(g.Role), strings.TrimSpace(role))
	})
}

// sentPOSRole is the pos_role a request carries, trimmed; empty when it sent
// none or sent "No POS Access".
func sentPOSRole(req types.UpdateUserRequest) string {
	if req.PosRole == nil {
		return ""
	}
	return strings.TrimSpace(*req.PosRole)
}

func (s *Service) currentEmployeePOSRole(ctx context.Context, employeeID string) string {
	employeeID = strings.TrimSpace(employeeID)
	if employeeID == "" {
		return ""
	}
	employee, err := s.crud.Get(ctx, "Employee", employeeID)
	if err != nil {
		if !apperr.IsNotFound(err) && !errors.Is(err, pgx.ErrNoRows) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "auth.user.employee_pos_role_lookup_failed",
				slog.String("employee_id", employeeID),
				logging.ErrorAttr(err),
			)
		}
		return ""
	}
	if employee == nil {
		return ""
	}
	return strings.TrimSpace(conv.AsString(employee["pos_role"]))
}

func isPlatformAdminRoleType(role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "platform_admin")
}
