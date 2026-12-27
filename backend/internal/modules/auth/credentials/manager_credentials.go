package credentials

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/validation"
)

const (
	// managerCredAttemptLimit / Window cap how many manager-credential checks a
	// given (email | caller) key may make before being throttled, mirroring the
	// MFA-code rate limiter.
	managerCredAttemptLimit  = 5
	managerCredAttemptWindow = 15 * time.Minute
)

// managerCredentialLimits keys the failure throttle on both the target email
// and the calling user so neither dimension can be exhausted. Only failed
// checks count: a busy store's manager is not locked out by approving.
func managerCredentialLimits(email, callerID string) []credentialFailureLimit {
	limits := make([]credentialFailureLimit, 0, 2)
	if email != "" {
		limits = append(limits, credentialFailureLimit{key: fmt.Sprintf("mgr-cred:email:%s", email), limit: managerCredAttemptLimit})
	}
	if callerID != "" {
		limits = append(limits, credentialFailureLimit{key: fmt.Sprintf("mgr-cred:caller:%s", callerID), limit: managerCredAttemptLimit})
	}
	return limits
}

// managerOnlyRoles are roles that satisfy the "manager_only" approver filter.
// supervisor, sales_rep, cashier, etc. are excluded.
var managerOnlyRoles = map[string]bool{
	"platform_admin":    true,
	"company_admin":     true,
	"tenant_admin":      true,
	"admin":             true,
	"manager":           true,
	"inventory_manager": true,
}

// approverTierRoles are roles that satisfy the DEFAULT "approver" filter for
// POS approval actions (void/refund/price-override/item-discount/returns).
// This is the authority gate enforced server-side: cashier, sales_rep and the
// inventory_* roles are intentionally excluded so a cashier can never approve.
var approverTierRoles = map[string]bool{
	"platform_admin": true,
	"company_admin":  true,
	"tenant_admin":   true,
	"admin":          true,
	"manager":        true,
	"supervisor":     true,
}

// rolesSatisfyApproverFilter reports whether any role the person holds carries
// the approver authority of roleSatisfiesApproverFilter.
func rolesSatisfyApproverFilter(roles []string, approverRoleFilter string) bool {
	return slices.ContainsFunc(roles, func(role string) bool {
		return roleSatisfiesApproverFilter(role, approverRoleFilter)
	})
}

// roleSatisfiesApproverFilter reports whether the given role meets the approver
// authority required by approverRoleFilter. "manager_only" requires a
// manager-tier role; any other value (incl. the default "approver") requires an
// approver-tier role. Fails closed: an unknown/empty role never satisfies it.
func roleSatisfiesApproverFilter(role, approverRoleFilter string) bool {
	normalizedRole := strings.ToLower(strings.TrimSpace(role))
	if normalizedRole == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(approverRoleFilter), "manager_only") {
		return managerOnlyRoles[normalizedRole]
	}
	return approverTierRoles[normalizedRole]
}

// VerifyManagerCredentials authenticates a manager/supervisor via email+password
// without modifying the caller's active browser session.
// It validates the approver role and returns the employee record on success.
func (s *Service) VerifyManagerCredentials(
	ctx context.Context,
	req types.VerifyManagerCredentialsRequest,
) (types.AuthActionResponse, error) {
	// 1. Validate input
	if strings.TrimSpace(req.Email) == "" {
		return types.AuthActionResponse{}, apperr.Validation("email is required")
	}
	if err := validation.Email("email", req.Email); err != nil {
		return types.AuthActionResponse{}, err
	}
	if req.Password == "" {
		return types.AuthActionResponse{}, apperr.Validation("password is required")
	}

	// 2. Resolve tenant scope so company matching works correctly
	resolvedScope, err := tenant.ResolveScope(ctx, "", req.CompanyID)
	if err != nil {
		return types.AuthActionResponse{}, err
	}

	// 2b. Throttle this server-side password check. Without a limit the POS
	// approval endpoint is a password oracle a cashier could use to
	// brute-force manager passwords.
	email := strings.ToLower(strings.TrimSpace(req.Email))
	limits := managerCredentialLimits(email, strings.TrimSpace(resolvedScope.UserID))
	if err := s.checkCredentialFailureLimits(ctx, managerCredAttemptWindow, limits...); err != nil {
		return types.AuthActionResponse{}, err
	}

	// 3. Verify the credentials directly. Running the interactive Login here
	// opened a session (refresh token, last_login, login events) on every
	// approval and could never pass for managers who use MFA.
	manager, err := s.verifyManagerPassword(ctx, resolvedScope.TenantID, email, req.Password, req.MFACode)
	if err != nil {
		// Only a wrong answer counts: a failed read is not the person's mistake.
		if apperr.IsClientStatus(err) {
			s.recordCredentialFailure(ctx, managerCredAttemptWindow, limits...)
		}
		return types.AuthActionResponse{}, err
	}

	authUserID := manager.ID

	// 4. Check that the authenticated user has POS access at all
	if err := s.checkPOSRoleAccess(ctx, authUserID, req.RegisterID); err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "pos.role_access.denied",
			slog.String("module", "auth"),
			slog.String("operation", "VerifyManagerCredentials"),
			slog.String("failure_location", "auth.service.VerifyManagerCredentials"),
			slog.String("user_id", authUserID),
			slog.String("error_kind", string(logging.ErrorKindDomain)),
			logging.ErrorAttr(err),
		)
		if !apperr.IsClientStatus(err) {
			return types.AuthActionResponse{}, err
		}
		return types.AuthActionResponse{}, apperr.Forbidden("insufficient_role: POS access not granted")
	}

	// 5. Enforce the approver-tier authority for EVERY filter — not only
	// "manager_only". The default "approver" filter must also reject roles
	// that lack approval authority (cashier/sales_rep/inventory_*), so a
	// cashier's email+password is never accepted as a valid approver.
	roles, elsewhere, roleErr := s.approverRoles(ctx, authUserID, req.RegisterID)
	if roleErr != nil {
		return types.AuthActionResponse{}, logging.LogInfraErrorAndReturn(ctx, "auth.credentials.approver_roles_failed", "auth.service", "approver_roles", roleErr)
	}
	if !rolesSatisfyApproverFilter(roles, req.ApproverRoleFilter) {
		return types.AuthActionResponse{}, refuseApprover(elsewhere)
	}

	// 6. Look up linked employee record for company matching and response enrichment
	employee, err := s.findEmployeeWithFallback(ctx, map[string]any{"user_id": authUserID})
	if err != nil {
		return types.AuthActionResponse{}, err
	}
	// As for a PIN approval: someone who no longer works here (left, on
	// leave, suspended) approves nothing, whatever their login still allows.
	if employee != nil && !identity.EmployeeWorksTill(ctx, s.crud, employee, time.Now()) {
		return types.AuthActionResponse{}, apperr.Forbidden("insufficient_role: the approver is not an active employee of this company")
	}
	if employee != nil && req.CompanyID != "" {
		if !s.employeeAllowedForPOSStore(ctx, employee, req.CompanyID) {
			return types.AuthActionResponse{}, apperr.Forbidden(
				"insufficient_role: this account does not have access to this company's POS",
			)
		}
	}

	// 7. Respond with the linked employee, or a minimal one built from the
	// account when the approver has no employee record in this company.
	responseEmployee := employeeResponse(ctx, employee)
	if responseEmployee == nil {
		responseEmployee = map[string]any{
			"id":        authUserID,
			"user_id":   authUserID,
			"full_name": manager.FullName,
			"email":     manager.Email,
		}
	}

	data := map[string]any{
		"verified": true,
		"employee": responseEmployee,
		"user":     manager,
	}
	if err := s.attachApprovalToken(ctx, data, authUserID, resolvedScope.TenantID, resolvedScope.CompanyID, req.ApprovalTarget); err != nil {
		return types.AuthActionResponse{}, err
	}
	return types.AuthActionResponse{Success: true, Data: data}, nil
}

// verifyManagerPassword checks an approver's email, password and (when the
// account uses MFA) TOTP code without starting a login session. Every failure
// returns the same generic error so the endpoint does not reveal which part
// was wrong or whether the email exists.
func (s *Service) verifyManagerPassword(ctx context.Context, tenantID, email, password, mfaCode string) (*types.User, error) {
	invalid := apperr.Forbidden("invalid_credentials: invalid email or password")
	// The approver's password shares the sign-in lockout budget, or this
	// check would be a second channel to keep guessing a locked account's
	// password. A locked account answers like a wrong password.
	if s.lockout != nil {
		if err := s.lockout.Check(ctx, email); err != nil {
			var locked *platformauth.AccountLockedError
			if errors.As(err, &locked) {
				return nil, invalid
			}
			return nil, err
		}
	}
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, types.ErrUserNotFound) {
			s.recordLoginFailure(ctx, email)
			return nil, invalid
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "auth.manager_credentials.lookup_failed", "auth.service", "find_by_email", err)
	}
	if user == nil || strings.TrimSpace(user.PasswordHash) == "" {
		return nil, invalid
	}
	if tenantID != "" && strings.TrimSpace(user.TenantID) != "" && user.TenantID != tenantID {
		return nil, invalid
	}
	if !identity.AccountUsable(user.IsActive, user.Status) || (user.IsVerified != nil && !*user.IsVerified) {
		return nil, invalid
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		s.recordLoginFailure(ctx, email)
		return nil, invalid
	}
	if s.mfa.TwoFactorEnabled(ctx, user, tenantID) {
		if strings.TrimSpace(mfaCode) == "" {
			return nil, apperr.Forbidden("mfa_required: enter the approver's authentication code")
		}
		if !s.mfa.VerifyToken(ctx, user, tenantID, mfaCode) {
			return nil, apperr.Forbidden("invalid multi-factor authentication code")
		}
	}
	return user, nil
}

// recordLoginFailure counts a wrong password against the sign-in lockout.
func (s *Service) recordLoginFailure(ctx context.Context, email string) {
	if s.lockout != nil {
		s.lockout.RecordFailure(ctx, email)
	}
}
