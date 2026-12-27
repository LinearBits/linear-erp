package credentials

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	posCredAttemptLimit  = 5
	posCredAttemptWindow = 15 * time.Minute
	// posCredCallerFailureLimit caps failed PIN/badge checks per calling session
	// (shared terminal) across all employees and badges.
	posCredCallerFailureLimit = 20
)

// attemptCounter is implemented by the platform rate limiters. It reads a key's
// hit count without recording one, so credential checks can throttle failed
// attempts only: successful logins on a busy shared terminal must not lock it.
type attemptCounter interface {
	Count(ctx context.Context, key string, window time.Duration) (int, error)
}

type credentialFailureLimit struct {
	key   string
	limit int
}

// checkCredentialFailureLimits rejects when any key already holds its limit of
// failures inside window. Limiters that cannot count without recording fall
// back to counting every attempt.
func (s *Service) checkCredentialFailureLimits(
	ctx context.Context,
	window time.Duration,
	limits ...credentialFailureLimit,
) error {
	counter, canCount := s.rateLimiter.(attemptCounter)
	for _, l := range limits {
		if l.key == "" {
			continue
		}
		var allowed bool
		if canCount {
			n, err := counter.Count(ctx, l.key, window)
			if err != nil {
				return logging.LogInfraErrorAndReturn(
					ctx, "auth.credential.rate_limit_failed", "auth.service", "rate_limit_count", err,
				)
			}
			allowed = n < l.limit
		} else {
			var err error
			allowed, err = s.rateLimiter.Allow(ctx, l.key, l.limit, window)
			if err != nil {
				return logging.LogInfraErrorAndReturn(
					ctx, "auth.credential.rate_limit_failed", "auth.service", "rate_limit_allow", err,
				)
			}
		}
		if !allowed {
			return apperr.RateLimited("too many verification attempts; try again later")
		}
	}
	return nil
}

// recordCredentialFailure counts one failed attempt against every key.
func (s *Service) recordCredentialFailure(
	ctx context.Context,
	window time.Duration,
	limits ...credentialFailureLimit,
) {
	if _, canCount := s.rateLimiter.(attemptCounter); !canCount {
		return // already counted by checkCredentialFailureLimits
	}
	for _, l := range limits {
		if l.key == "" {
			continue
		}
		if _, err := s.rateLimiter.Allow(ctx, l.key, l.limit, window); err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "auth.credential.record_failure_failed",
				logging.ErrorAttr(err),
				slog.String(logging.FieldFailureLocation, "auth.service.recordCredentialFailure"),
			)
		}
	}
}

func posCallerLimit(callerID string) credentialFailureLimit {
	if strings.TrimSpace(callerID) == "" {
		return credentialFailureLimit{}
	}
	return credentialFailureLimit{key: fmt.Sprintf("pos-cred:caller:%s", callerID), limit: posCredCallerFailureLimit}
}

func posTargetLimit(key string) credentialFailureLimit {
	return credentialFailureLimit{key: key, limit: posCredAttemptLimit}
}

// checkPOSRoleAccess verifies that the user may operate a POS terminal: a
// built-in POS role, or any other (custom) role that grants pos:edit, the
// permission terminal operation needs.
func (s *Service) checkPOSRoleAccess(ctx context.Context, userID, registerID string) error {
	roles, _, err := s.rolesAtRegister(ctx, userID, registerID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.pos.role_resolve_failed", "auth.service", "get_effective_role", err,
		)
	}
	if len(roles) == 0 {
		return apperr.Forbidden("user does not have POS access")
	}
	if slices.ContainsFunc(roles, identity.RoleWorksTill) {
		return nil
	}
	scope := tenant.FromContext(ctx)
	if scope.TillRegisterID == "" && registerID != "" {
		scope.TillRegisterID = registerID
		ctx = tenant.WithScope(ctx, scope)
	}
	if pluginkit.AuthorizationFromRegistry(s.registry).Authorize(ctx, plugincaps.AuthorizeRequest{
		UserID:    userID,
		TenantID:  scope.TenantID,
		CompanyID: scope.CompanyID,
		Resource:  "pos",
		Action:    plugincaps.ActionEdit,
	}).Allowed {
		return nil
	}
	return apperr.Forbidden("user does not have POS access")
}

// rolesAtRegister are the types of the roles userID holds that count at the
// register the request comes from: a till sign-in's own, else the one the
// request names. elsewhere reports that a role was left out because it covers
// other branches. Without a register every role counts.
func (s *Service) rolesAtRegister(ctx context.Context, userID, registerID string) (roles []string, elsewhere bool, err error) {
	held, err := s.userRepo.GetResolvedRoleIdentity(ctx, userID)
	if err != nil || held == nil {
		return nil, false, err
	}
	scope := tenant.FromContext(ctx)
	if scope.TillRegisterID != "" {
		registerID = scope.TillRegisterID
	}
	grants := held.Grants()
	here := platformauth.GrantsAtRegister(ctx, scope.TenantID, scope.CompanyID, registerID, grants)
	for _, g := range here {
		roles = append(roles, g.Role)
	}
	return roles, len(here) < len(grants), nil
}

// approverRoles are the roles userID may approve with at the register. A role
// limited to some branches approves only where the register is known to be in
// one of them.
func (s *Service) approverRoles(ctx context.Context, userID, registerID string) (roles []string, elsewhere bool, err error) {
	if strings.TrimSpace(registerID) != "" || tenant.FromContext(ctx).TillRegisterID != "" {
		return s.rolesAtRegister(ctx, userID, registerID)
	}
	held, err := s.userRepo.GetResolvedRoleIdentity(ctx, userID)
	if err != nil || held == nil {
		return nil, false, err
	}
	for _, g := range held.Grants() {
		if len(g.WarehouseIDs) > 0 {
			elsewhere = true
			continue
		}
		roles = append(roles, g.Role)
	}
	return roles, elsewhere, nil
}

// refuseApprover says why someone may not approve.
func refuseApprover(elsewhere bool) error {
	if elsewhere {
		return apperr.Forbidden("insufficient_role: this person's role covers other branches; ask a manager or supervisor of this one")
	}
	return apperr.Forbidden("insufficient_role: a manager or supervisor role is required to approve this action")
}

// validateApproverAuthority enforces, server-side, that the verified employee
// actually holds the approver authority required for a manager-approval action
// (void/refund/price-override/item-discount/returns). It mirrors the approver-tier
// check in VerifyManagerCredentials and must be applied whenever the PIN/badge
// verification is used as an approval gate (i.e. when an approver filter is
// supplied). The client-side isPosApproverRole filter is NOT the authority gate.
//
// approverRoleFilter follows the same contract as VerifyManagerCredentials:
// "manager_only" requires a manager-tier role; any other value (incl. the
// default "approver") requires an approver-tier role. Fails closed when the
// role cannot be resolved.
func (s *Service) validateApproverAuthority(ctx context.Context, userID, registerID, approverRoleFilter string) error {
	roles, elsewhere, err := s.approverRoles(ctx, userID, registerID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "auth.credentials.approver_roles_failed", "auth.service", "approver_roles", err)
	}
	if !rolesSatisfyApproverFilter(roles, approverRoleFilter) {
		return refuseApprover(elsewhere)
	}
	return nil
}

// employeeStandalonePOSEligible reports whether Employee.pos_role is set to a terminal POS staff role.
func employeeStandalonePOSEligible(employee map[string]any) bool {
	if employee == nil {
		return false
	}
	return identity.RoleWorksTill(conv.AsString(employee["pos_role"]))
}

// employeeMatchesRequestCompany enforces POS login is bound to the store company when the
// client supplies company_id (prevents cross-company match after relaxed Employee List).
func employeeMatchesRequestCompany(employee map[string]any, requestCompanyID string) bool {
	reqCo := strings.TrimSpace(requestCompanyID)
	if reqCo == "" {
		return true
	}
	empCo := strings.TrimSpace(conv.AsString(employee["company_id"]))
	if empCo == "" {
		return false
	}
	return strings.EqualFold(empCo, reqCo)
}

// employeeAllowedForPOSStore allows PIN/badge login when the employee row matches the store
// company, or when the linked auth user has an explicit active role for that company (multi-company staff).
func (s *Service) employeeAllowedForPOSStore(
	ctx context.Context,
	employee map[string]any,
	requestCompanyID string,
) bool {
	if employeeMatchesRequestCompany(employee, requestCompanyID) {
		return true
	}
	reqCo := strings.TrimSpace(requestCompanyID)
	if reqCo == "" {
		return false
	}
	uid := strings.TrimSpace(conv.AsString(employee["user_id"]))
	if uid == "" {
		return false
	}
	ok, err := s.userRepo.UserHasActiveRoleForCompany(ctx, uid, reqCo)
	return err == nil && ok
}

// findEmployeeWithFallback looks up an Employee by the given filters.
func (s *Service) findEmployeeWithFallback(ctx context.Context, filters map[string]any) (map[string]any, error) {
	if len(filters) == 0 {
		return nil, nil
	}
	res1 := pagination.Resolve(1, 1)
	scope := tenant.FromContext(ctx)
	if scope.CompanyID != "" {
		filters["company_id"] = scope.CompanyID
	}
	if scope.TenantID != "" {
		filters["tenant_id"] = scope.TenantID
	}
	items, _, err := s.hr.ListEmployees(ctx, filters, int32(res1.Size), int32(res1.Offset))
	if err != nil && !apperr.IsClientStatus(err) {
		return nil, logging.LogInfraErrorAndReturn(
			ctx, "auth.credentials.employee_lookup_failed", "auth.credentials.findEmployeeWithFallback", "list_employees", err,
		)
	}
	if len(items) == 0 {
		return nil, nil
	}
	if scope.TenantID != "" {
		itemTenantID := conv.AsString(items[0]["tenant_id"])
		if strings.TrimSpace(itemTenantID) != "" &&
			strings.TrimSpace(itemTenantID) != strings.TrimSpace(scope.TenantID) {
			return nil, nil
		}
	}
	if scope.CompanyID != "" {
		itemCompanyID := conv.AsString(items[0]["company_id"])
		if strings.TrimSpace(itemCompanyID) != "" &&
			strings.TrimSpace(itemCompanyID) != strings.TrimSpace(scope.CompanyID) {
			return nil, nil
		}
	}
	return items[0], nil
}

// verifyEmployeeAccess performs common validation for POS login (status, company matching, roles).
func (s *Service) verifyEmployeeAccess(
	ctx context.Context,
	employee map[string]any,
	requestCompanyID, registerID string,
) (map[string]any, error) {
	if employee == nil {
		return nil, apperr.NotFoundMsg("employee not found")
	}

	// 1. Check Employment Status: only working employees may sign in or approve
	// (suspended, on_leave, resigned, inactive ... are refused), up to and
	// including their last working day.
	if !identity.EmployeeWorksTill(ctx, s.crud, employee, time.Now()) {
		return nil, apperr.Forbidden("employee account is not active")
	}

	// 2. Enforce Company Access
	if !s.employeeAllowedForPOSStore(ctx, employee, requestCompanyID) {
		return nil, apperr.Forbidden("employee does not have access to this company's POS")
	}

	// 3. Resolve Linked User (if any)
	uid := strings.TrimSpace(conv.AsString(employee["user_id"]))
	var linkedUser any
	if uid != "" {
		user, err := s.userRepo.FindByID(ctx, uid)
		if err != nil || user == nil {
			return nil, apperr.Forbidden("linked user account not found")
		}
		if !identity.AccountUsable(user.IsActive, user.Status) {
			return nil, authtypes.ErrUserSuspended
		}
		linkedUser = user
	}

	// 4. Role Eligibility Check
	// If linked to a user, they are eligible if the user role allows POS OR if the employee row has a terminal pos_role.
	// If standalone, they MUST have a terminal pos_role.
	eligible := false
	if linkedUser != nil {
		// Try User Role first (allows Admins/Managers even if Employee.pos_role is empty)
		if err := s.checkPOSRoleAccess(ctx, uid, registerID); err == nil {
			eligible = true
		}
	}

	if !eligible && employeeStandalonePOSEligible(employee) {
		// The staff record does not open a till their account's roles leave to
		// other branches.
		elsewhere := false
		if uid != "" {
			var err error
			if _, elsewhere, err = s.rolesAtRegister(ctx, uid, registerID); err != nil {
				return nil, apperr.Internal("read the person's roles at the register", err)
			}
		}
		eligible = !elsewhere
	}

	if !eligible {
		return nil, apperr.Forbidden("employee role is not eligible for POS terminal access")
	}

	return map[string]any{
		"employee": employee,
		"user":     linkedUser,
	}, nil
}

// ChangeEmployeePIN sets the POS PIN of the employee linked to userID (or
// whose id it is). See ChangeEmployeePINDirect for currentPIN.
func (s *Service) ChangeEmployeePIN(ctx context.Context, userID, currentPIN, newPIN string) error {
	// 1. Try to find linked employee first
	employee, err := s.findEmployeeWithFallback(ctx, map[string]any{"user_id": userID})
	if employee == nil && err == nil {
		// Fallback: try finding employee by ID directly (in case userID passed is actually employeeID)
		employee, err = s.findEmployeeWithFallback(ctx, map[string]any{"id": userID})
	}
	if err != nil {
		return err
	}

	if employee != nil {
		empID := conv.AsString(employee["id"])
		return s.ChangeEmployeePINDirect(ctx, empID, currentPIN, newPIN)
	}

	return apperr.NotFoundMsg("employee not found")
}

// ChangeOwnPIN sets the caller's own POS PIN. It needs no employee:edit: the
// caller proves it is them with their current PIN, checked under the failure
// limits of a PIN sign-in so it cannot be used to guess someone's PIN. A
// first PIN needs none: there is nothing to prove against, and a new member
// could otherwise never get one.
func (s *Service) ChangeOwnPIN(ctx context.Context, currentPIN, newPIN string) error {
	scope := tenant.FromContext(ctx)
	var employee map[string]any
	var err error
	if id := strings.TrimSpace(scope.EmployeeID); id != "" {
		employee, err = s.findEmployeeWithFallback(ctx, map[string]any{"id": id})
	}
	if err == nil && employee == nil && strings.TrimSpace(scope.UserID) != "" {
		employee, err = s.findEmployeeWithFallback(ctx, map[string]any{"user_id": strings.TrimSpace(scope.UserID)})
	}
	if err != nil {
		return err
	}
	if employee == nil {
		return apperr.NotFoundMsg("you have no employee record in this company")
	}
	employeeID := conv.AsString(employee["id"])
	stored, err := s.crud.Get(ctx, "Employee", employeeID)
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "auth.employee_pin.read_failed", "auth.service", "get_employee", err)
	}
	if strings.TrimSpace(conv.AsString(stored["pos_pin_hash"])) == "" {
		currentPIN = ""
	} else if strings.TrimSpace(currentPIN) == "" {
		return apperr.Validation("enter your current PIN")
	}
	return s.ChangeEmployeePINDirect(ctx, employeeID, currentPIN, newPIN)
}

// ValidatePOSPIN is the rule every POS PIN is set under: 4 to 8 digits.
func ValidatePOSPIN(pin string) error {
	if len(pin) < 4 {
		return apperr.Validation("PIN must be at least 4 digits")
	}
	if len(pin) > 8 {
		return apperr.Validation("PIN must be at most 8 digits")
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return apperr.Validation("PIN must contain only digits")
		}
	}
	return nil
}

// ChangeEmployeePINDirect sets the pos_pin_hash directly on an Employee record.
// A currentPIN, sent by a dialog that asks for it, must be the stored one; an
// empty one is a reset by someone who may set this employee's PIN.
func (s *Service) ChangeEmployeePINDirect(ctx context.Context, employeeID, currentPIN, newPIN string) error {
	if strings.TrimSpace(employeeID) == "" {
		return apperr.Validation("employee_id is required")
	}
	if err := ValidatePOSPIN(newPIN); err != nil {
		return err
	}
	if err := s.assertCanSetEmployeePIN(ctx, employeeID); err != nil {
		return err
	}
	if currentPIN != "" {
		if err := s.checkCurrentEmployeePIN(ctx, employeeID, currentPIN); err != nil {
			return err
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPIN), HashCost)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.employee_pin.hash_failed", "auth.service", "hash_pin", err,
		)
	}
	var fingerprint any
	if fps := identity.PINFingerprints(s.pinKeys, tenant.FromContext(ctx).TenantID, newPIN); len(fps) > 0 {
		fingerprint = fps[0]
		if err := s.refusePINUnderOlderKey(ctx, employeeID, fps[1:]); err != nil {
			return err
		}
	}
	updated, err := s.crud.Update(ctx, "Employee", employeeID, map[string]any{
		"pos_pin_hash":        string(hash),
		"pos_pin_fingerprint": fingerprint,
	})
	if pgerr.IsUniqueViolationOf(err, pinFingerprintIndex) {
		return errPINInUse
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.employee_pin.update_failed", "auth.service", "update_employee", err,
		)
	}
	s.unlockTill(ctx, strings.TrimSpace(conv.AsString(updated["user_id"])))
	return nil
}

// checkCurrentEmployeePIN compares pin with the employee's stored PIN under the
// failure limits of a PIN sign-in, so a PIN change cannot be used to guess it.
func (s *Service) checkCurrentEmployeePIN(ctx context.Context, employeeID, pin string) error {
	callerLimit := posCallerLimit(tenant.FromContext(ctx).UserID)
	stored, err := s.crud.Get(ctx, "Employee", employeeID)
	if err != nil && !apperr.IsNotFound(err) {
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.employee_pin.read_failed", "auth.service", "get_employee", err,
		)
	}
	targetLimit := posPINLimit(employeeID, stored)
	if err := s.checkCredentialFailureLimits(ctx, posCredAttemptWindow, callerLimit, targetLimit); err != nil {
		return err
	}
	if !employeePINMatches(stored, pin) {
		s.recordCredentialFailure(ctx, posCredAttemptWindow, targetLimit, callerLimit)
		return apperr.Forbidden("current PIN is incorrect")
	}
	return nil
}

// assertCanSetEmployeePIN stops an employee editor from setting the POS PIN of
// someone who may approve voids/refunds (or who outranks them) and then
// approving with it. Employees may always set their own PIN.
func (s *Service) assertCanSetEmployeePIN(ctx context.Context, employeeID string) error {
	scope := tenant.FromContext(ctx)
	if scope.IsPlatformSuperUser() || tenant.IsPlatformAdminRole(scope.Role) {
		return nil
	}
	employee, err := s.findEmployeeWithFallback(ctx, map[string]any{"id": employeeID})
	if err != nil {
		return err
	}
	if employee == nil {
		return apperr.NotFoundMsg("employee not found")
	}
	targetUserID := strings.TrimSpace(conv.AsString(employee["user_id"]))
	if targetUserID != "" && targetUserID == strings.TrimSpace(scope.UserID) {
		return nil
	}
	if scope.EmployeeID != "" && strings.TrimSpace(scope.EmployeeID) == employeeID {
		return nil
	}
	targetRoles := []string{conv.AsString(employee["pos_role"])}
	if targetUserID != "" && s.userRepo != nil {
		held, err := s.userRepo.GetEffectiveRolesForUser(ctx, targetUserID)
		if err != nil {
			return logging.LogInfraErrorAndReturn(
				ctx, "auth.employee_pin.target_role_failed", "auth.service", "get_effective_role", err,
			)
		}
		targetRoles = append(targetRoles, held...)
	}
	for _, role := range targetRoles {
		role = strings.ToLower(strings.TrimSpace(role))
		if approverTierRoles[role] && access.CallerRank(ctx) >= access.RoleRank(role, "") {
			return apperr.Forbidden("you cannot set the POS PIN of an employee with equal or higher authority")
		}
	}
	return nil
}
