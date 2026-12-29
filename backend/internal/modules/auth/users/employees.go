package users

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/entitlements"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy/rowpolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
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
// The account is found by either link: its own employee_id, or the record's
// user_id (the person's record in a second company). A person who still works
// in another company of the workspace keeps the login: leaving one company
// ends only that company's roles. Leaving the last one closes the login.
//
// Only an active login is deactivated and only an inactive one reactivated: a
// locked or suspended account keeps that status. Changing the login is held to
// the same rule as updateUser: employee:edit alone must not lock out an
// account that outranks the caller, nor reopen one of the caller's own rank
// (an administrator may have closed it).
func (s *Service) SyncEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error {
	return s.syncEmployeeLogin(ctx, employeeID, employmentStatus, true)
}

// CheckEmployeeLoginStatus refuses a caller who may not carry employmentStatus
// onto the employee's login, and changes nothing. HR asks when somebody sets the
// last working day: a job without a caller closes the login after it. One's own
// departure is one's own to announce.
func (s *Service) CheckEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error {
	return s.syncEmployeeLogin(ctx, employeeID, employmentStatus, false)
}

func (s *Service) syncEmployeeLogin(ctx context.Context, employeeID, employmentStatus string, save bool) error {
	employeeID = strings.TrimSpace(employeeID)
	status, ok := entitypolicy.NormalizeEmploymentStatus(employmentStatus)
	if employeeID == "" || !ok {
		return nil
	}
	linkedUser, companyID, err := s.employeeAccount(ctx, employeeID)
	if err != nil || linkedUser == nil {
		return err
	}
	if !save && strings.TrimSpace(linkedUser.ID) == strings.TrimSpace(tenant.FromContext(ctx).UserID) {
		return nil
	}
	target := loginStatusForEmployment(status)
	if target == "inactive" && companyID != "" {
		elsewhere, err := s.worksElsewhere(ctx, linkedUser, employeeID, companyID, status)
		if err != nil {
			return err
		}
		if elsewhere {
			return s.endCompanyRoles(ctx, linkedUser, employeeID, companyID, save)
		}
	}

	loginStatus := linkedUser.Status
	switch {
	case target == "inactive" && linkedUser.Status == "active":
		loginStatus = "inactive"
	case target == "active" && linkedUser.Status == "inactive":
		loginStatus = "active"
	}
	if loginStatus == linkedUser.Status {
		return nil
	}
	scope, err := s.employeeSyncScope(ctx, linkedUser)
	if err != nil {
		return err
	}
	// The same rules as changing the account's status under Users: not one's
	// own (an owner who marked their own employee record "on leave" lost the
	// sign-in, and with it the workspace's only admin), not the last admin,
	// and never for an account that outranks the caller. An equal rank may
	// close the login (an HR officer ends a colleague's employment, and the
	// sign-in follows), but only a higher one reopens it.
	if err := s.assertCanManageUser(ctx, scope, linkedUser, loginStatus == "active"); err != nil || !save {
		return err
	}
	if err := s.checkStatusChange(ctx, scope, linkedUser, loginStatus); err != nil {
		return err
	}
	deactivated := loginStatus == "inactive" && linkedUser.Status != "inactive"
	before := *linkedUser
	linkedUser.Status = loginStatus
	if err := s.txMgr.WithTx(ctx, func(ctx context.Context, _ db.Tx) error {
		if err := entitlements.AdmitPeople(ctx, linkedUser.TenantID, func() error {
			return s.userRepo.UpdateStatus(ctx, linkedUser)
		}); err != nil {
			return err
		}
		return s.announceAccountStatus(rulehooks.Settled(ctx), &before, linkedUser)
	}); err != nil {
		return apperr.Wrap("carry the employment status onto the linked user account", err)
	}
	s.audit.Write(accountScope(ctx, linkedUser), "Auth", linkedUser.ID, "user_status_changed", map[string]any{
		"previous_status": before.Status, "status": loginStatus, "employment_status": status,
	})
	if deactivated {
		s.afterCommit(ctx, func() { s.revokeLinkedUserSessions(ctx, linkedUser.ID, employeeID) })
	} else {
		s.afterCommit(ctx, func() { platformauth.ForgetUserStatus(linkedUser.ID) })
	}
	return nil
}

// employeeAccount is the account an employee record belongs to and the
// record's company: the account linking to it (users.employee_id), else the
// one it links to (employees.user_id).
func (s *Service) employeeAccount(ctx context.Context, employeeID string) (*types.User, string, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	var recordUser string
	if emp, err := s.getEmployeeRow(ctx, employeeID); err == nil && emp != nil {
		companyID = stringutil.FirstNonEmpty(strings.TrimSpace(conv.AsString(emp["company_id"])), companyID)
		recordUser = strings.TrimSpace(conv.AsString(emp["user_id"]))
	} else if err != nil && !apperr.IsNotFound(err) && !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", err
	}
	user, err := s.userRepo.FindByEmployeeID(ctx, employeeID)
	if err != nil && !errors.Is(err, types.ErrUserNotFound) {
		return nil, "", err
	}
	if user == nil && recordUser != "" {
		user, err = s.userRepo.FindByID(ctx, recordUser)
		if errors.Is(err, types.ErrUserNotFound) {
			return nil, "", nil
		}
		if err != nil {
			return nil, "", err
		}
	}
	return user, companyID, nil
}

// worksElsewhere reports whether the person still works in another company than
// companyID, where the record employeeID now has status. A role without an
// employee record counts for somebody who left: the roles they lose do not come
// back when a leave of absence ends.
func (s *Service) worksElsewhere(ctx context.Context, user *types.User, employeeID, companyID, status string) (bool, error) {
	hr, err := s.hrAccounts(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) || (err == nil && hr == nil) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Internal("find the person's employee records", err)
	}
	tenantID := stringutil.FirstNonEmpty(strings.TrimSpace(tenant.FromContext(ctx).TenantID), user.TenantID)
	records, err := hr.AccountEmployments(ctx, tenantID, user.ID, user.EmployeeID)
	if err != nil {
		return false, apperr.Internal("list the person's employee records", err)
	}
	recorded := map[string]bool{strings.TrimSpace(companyID): true}
	for _, r := range records {
		if r.ID != employeeID && !r.Over && loginStatusForEmployment(r.EmploymentStatus) == "active" {
			return true, nil
		}
		recorded[strings.TrimSpace(r.CompanyID)] = true
	}
	if status != "terminated" && status != "resigned" {
		return false, nil
	}
	return s.hasRoleElsewhere(ctx, tenantID, user.ID, recorded)
}

// hasRoleElsewhere reports whether the account has a role in a company that
// keeps no employee record of the person (an outside accountant, a role older
// than those records). A workspace-wide role belongs to no company somebody
// can leave, so whoever has one is closed as a whole.
func (s *Service) hasRoleElsewhere(ctx context.Context, tenantID, userID string, recorded map[string]bool) (bool, error) {
	scope := tenant.FromContext(ctx)
	identity, err := s.userRepo.GetResolvedRoleIdentity(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, UserID: scope.UserID, Role: scope.Role}), userID)
	if err != nil {
		return false, apperr.Internal("read the person's roles", err)
	}
	if identity == nil || identity.CompanyID == "" ||
		slices.ContainsFunc(identity.Others, func(g tenant.RoleGrant) bool { return g.CompanyID == "" }) {
		return false, nil
	}
	roles, err := s.userRepo.GetCompanyAccess(ctx, userID)
	if err != nil {
		return false, apperr.Internal("list the person's roles", err)
	}
	return slices.ContainsFunc(roles, func(a types.UserCompanyAccess) bool { return !recorded[a.CompanyID] }), nil
}

// endCompanyRoles ends the account's roles in companyID, where its employee
// record just stopped working, and keeps the login for the companies the
// person still works in.
func (s *Service) endCompanyRoles(ctx context.Context, user *types.User, employeeID, companyID string, save bool) error {
	scope, err := s.employeeSyncScope(ctx, user)
	if err != nil {
		return err
	}
	if err := s.assertCanManageUser(ctx, scope, user, false); err != nil || !save {
		return err
	}
	tenantID := stringutil.FirstNonEmpty(scope.TenantID, user.TenantID)
	rows, _, err := s.crud.List(ctx, "UserRole", map[string]any{
		"member_id": user.ID, "tenant_id": tenantID, "company_id": companyID, "__skip_total": true,
	}, 100, 0)
	if err != nil {
		return apperr.Internal("list the person's roles in the company", err)
	}
	governed := rowpolicy.WithGovernedMutation(ctx, "UserRole")
	ended := 0
	for _, row := range rows {
		if strings.TrimSpace(conv.AsString(row["company_id"])) != companyID ||
			(row["is_active"] != nil && !conv.ToBool(row["is_active"])) ||
			strings.EqualFold(conv.AsString(row["status"]), "revoked") {
			continue
		}
		id := conv.AsString(row["id"])
		updated, err := s.crud.Update(governed, "UserRole", id, map[string]any{
			"is_active": false, "status": "revoked", "is_default": false,
		})
		if err != nil {
			return apperr.Internal("end the person's role in the company", err)
		}
		if err := crud.PublishStatusChange(rulehooks.Settled(tenant.WithRowScope(ctx, updated)), "UserRole", id, row, updated); err != nil {
			return err
		}
		s.audit.Write(tenant.WithRowScope(ctx, updated), "UserRole", id, "user_role.revoked", map[string]any{
			"member_id": user.ID, "role_type": updated["role_type"], "employee_id": employeeID,
		})
		ended++
	}
	if ended > 0 {
		s.afterCommit(ctx, func() {
			platformauth.PublishRBACPolicyInvalidation(tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID}), "")
			s.revokeAccessTokens(ctx, user.ID, employeeID)
			// Live connections opened in that company close on every replica;
			// they reconnect with the roles the person still holds.
			platformauth.SignOutUserEverywhere(user.ID)
		})
	}
	return nil
}

// employeeSyncScope is the caller's scope for a change HR's save makes to the
// account: an own account is refused, as under Users.
func (s *Service) employeeSyncScope(ctx context.Context, user *types.User) (tenant.Scope, error) {
	scope, err := access.UserManageableInScope(ctx, user)
	if err != nil {
		return tenant.Scope{}, err
	}
	if strings.TrimSpace(user.ID) == strings.TrimSpace(scope.UserID) && strings.TrimSpace(scope.UserID) != "" {
		return tenant.Scope{}, apperr.Validation("this employment status would close your own sign-in; ask another administrator to change it").
			WithDetails(map[string]any{"field": "employment_status", "reason": "own_account"})
	}
	return scope, nil
}

// afterCommit runs fn once the caller's transaction commits (at once when
// there is none): a rolled-back save must not sign anyone out.
func (s *Service) afterCommit(ctx context.Context, fn func()) {
	if !db.AfterCommit(ctx, fn) {
		fn()
	}
}

// revokeLinkedUserSessions signs a deactivated login out everywhere: its
// access tokens stop working on the next request instead of at expiry, and on
// every replica its live connections close and the cached "active" answer is
// dropped. Best-effort; a refresh is refused by the inactive status
// regardless.
func (s *Service) revokeLinkedUserSessions(ctx context.Context, userID, employeeID string) {
	s.revokeAccessTokens(ctx, userID, employeeID)
	platformauth.SignOutUserEverywhere(userID)
	if err := s.refreshStore.RevokeUser(ctx, userID); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.employee_status.revoke_refresh_failed",
			slog.String("user_id", userID),
			slog.String("employee_id", employeeID),
			logging.ErrorAttr(err),
		)
	}
}

// revokeAccessTokens makes the account's access tokens stop working, so its
// next request signs in again with its current roles.
func (s *Service) revokeAccessTokens(ctx context.Context, userID, employeeID string) {
	if err := s.jwtMgr.RevokeUserTokens(ctx, userID); err != nil {
		logging.InfraEvent(
			ctx, slog.LevelWarn, "auth.employee_status.revoke_user_tokens_failed",
			slog.String("user_id", userID),
			slog.String("employee_id", employeeID),
			logging.ErrorAttr(err),
		)
	}
}
