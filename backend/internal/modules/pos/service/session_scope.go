package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func posSessionPayloadString(payload map[string]any, keys ...string) string {
	if payload == nil {
		return ""
	}
	for _, key := range keys {
		v, ok := payload[key]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			if s := strings.TrimSpace(t); s != "" {
				return s
			}
		case float64:
			if t == float64(int64(t)) {
				return fmt.Sprintf("%.0f", t)
			}
		}
	}
	return ""
}

func int32ClampedFunc(v int) int32 {
	if v <= 0 {
		return 0
	}
	const maxInt32 = int(^uint32(0) >> 1)
	if v > maxInt32 {
		v = maxInt32
	}
	return int32(v)
}

// resolveOpenCashier returns the employee a session opens for. A cashier opens
// for themself (their linked employee); a session manager (pos:admin) may open
// for another active employee of the company. cashier_sessions.cashier_id is an
// employee id, never a user id.
func (s *DefaultService) resolveOpenCashier(ctx context.Context, requested string) (string, error) {
	scope := tenant.FromContext(ctx)
	authUserID := strings.TrimSpace(scope.UserID)
	if authUserID == "" {
		return "", apperr.Unauthorized("authenticated user is required to open a cashier session")
	}
	scopedEmpID := strings.TrimSpace(scope.EmployeeID)
	requested = strings.TrimSpace(requested)
	if requested == "" {
		emp, err := s.hrLookup.FindEmployeeByUser(ctx, scope.TenantID, scope.CompanyID, authUserID)
		if err != nil {
			if !apperr.IsNotFound(err) {
				return "", err
			}
			if scopedEmpID == "" {
				return "", apperr.Validation("your user is not linked to an employee of this company")
			}
			fallbackEmp, ferr := s.hrLookup.GetEmployee(ctx, scope.TenantID, scope.CompanyID, scopedEmpID)
			if ferr != nil {
				if apperr.IsNotFound(ferr) {
					return "", apperr.Validation("your user is not linked to an employee of this company")
				}
				return "", ferr
			}
			fallbackUserID := strings.TrimSpace(crud.Stringify(fallbackEmp["user_id"]))
			if fallbackUserID != "" && fallbackUserID != authUserID {
				return "", apperr.Validation("your user is not linked to an employee of this company")
			}
			requested = scopedEmpID
		} else {
			requested = strings.TrimSpace(crud.Stringify(emp["id"]))
		}
	}
	emp, err := s.activeEmployee(ctx, requested)
	if err != nil {
		return "", err
	}
	empUserID := strings.TrimSpace(crud.Stringify(emp["user_id"]))
	isOwnEmployee := empUserID == authUserID ||
		(scopedEmpID != "" && requested == scopedEmpID && (empUserID == "" || empUserID == authUserID))
	if !isOwnEmployee && !s.canManageSessions(ctx) {
		return "", apperr.Forbidden("cashier_id must be your own employee record")
	}
	return requested, nil
}

// activeEmployee loads an employee of the current company that may work a till.
func (s *DefaultService) activeEmployee(ctx context.Context, employeeID string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	emp, err := s.hrLookup.GetEmployee(ctx, scope.TenantID, scope.CompanyID, employeeID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil, apperr.Validation("cashier_id is not an employee of this company")
		}
		return nil, err
	}
	if !identity.EmployeeWorksTill(ctx, s.deps.CRUD, emp, s.deps.Now(ctx)) {
		return nil, apperr.Validation("cashier is not an active employee")
	}
	return emp, nil
}

// userEmployeeName is the display name of the employee linked to a user, or ""
// when the user has none. It names a session's closer (closed_by_name), which
// the client may not set.
func (s *DefaultService) userEmployeeName(ctx context.Context, userID string) string {
	userID = strings.TrimSpace(userID)
	if userID == "" || s.hrLookup == nil {
		return ""
	}
	scope := tenant.FromContext(ctx)
	emp, err := s.hrLookup.FindEmployeeByUser(ctx, scope.TenantID, scope.CompanyID, userID)
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pos.session.employee_name_lookup_failed",
				logging.ErrorAttr(err),
				slog.String("user_id", userID),
				slog.String(logging.FieldFailureLocation, "pos.service.userEmployeeName"),
				slog.String(logging.FieldFailureStep, "find_employee_by_user"),
			)
			return ""
		}
		scopedEmpID := strings.TrimSpace(scope.EmployeeID)
		if userID != strings.TrimSpace(scope.UserID) || scopedEmpID == "" {
			return ""
		}
		emp, err = s.hrLookup.GetEmployee(ctx, scope.TenantID, scope.CompanyID, scopedEmpID)
		if err != nil {
			if !apperr.IsNotFound(err) {
				logging.InfraEvent(
					ctx, slog.LevelWarn, "pos.session.employee_name_lookup_failed",
					logging.ErrorAttr(err),
					slog.String("employee_id", scopedEmpID),
					slog.String(logging.FieldFailureLocation, "pos.service.userEmployeeName"),
					slog.String(logging.FieldFailureStep, "get_employee"),
				)
			}
			return ""
		}
		if linkedUser := strings.TrimSpace(crud.Stringify(emp["user_id"])); linkedUser != "" && linkedUser != userID {
			return ""
		}
	}
	if emp == nil {
		return ""
	}
	return plugincaps.EmployeeDisplayName(emp)
}

// accountDisplayName is the name the server knows a signed-in user by: the
// linked employee's, else the account's full name or email ("" when neither
// can be read). It is never taken from the request.
func (s *DefaultService) accountDisplayName(ctx context.Context, userID string) string {
	if name := s.userEmployeeName(ctx, userID); name != "" {
		return name
	}
	users, err := s.userRoles.Resolve(ctx)
	if err != nil || users == nil {
		return ""
	}
	user, err := users.FindByID(ctx, userID)
	if err != nil || user == nil {
		if err != nil && !apperr.IsNotFound(err) {
			_ = s.LogInfraError(ctx, "users.find_by_id", err)
		}
		return ""
	}
	for _, key := range []string{"full_name", "email"} {
		if name := strings.TrimSpace(crud.Stringify(user[key])); name != "" {
			return name
		}
	}
	return ""
}

// employeeName returns an employee's display name ("" when unknown).
func (s *DefaultService) employeeName(ctx context.Context, employeeID string) string {
	if strings.TrimSpace(employeeID) == "" || s.hrLookup == nil {
		return ""
	}
	scope := tenant.FromContext(ctx)
	emp, err := s.hrLookup.GetEmployee(ctx, scope.TenantID, scope.CompanyID, employeeID)
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pos.session.employee_name_lookup_failed",
				logging.ErrorAttr(err),
				slog.String("employee_id", employeeID),
				slog.String(logging.FieldFailureLocation, "pos.service.employeeName"),
				slog.String(logging.FieldFailureStep, "get_employee"),
			)
		}
		return ""
	}
	if emp == nil {
		return ""
	}
	return plugincaps.EmployeeDisplayName(emp)
}

// employeeUserID returns the auth user linked to an employee ("" when none).
func (s *DefaultService) employeeUserID(ctx context.Context, employeeID string) (string, error) {
	if strings.TrimSpace(employeeID) == "" {
		return "", nil
	}
	scope := tenant.FromContext(ctx)
	emp, err := s.hrLookup.GetEmployee(ctx, scope.TenantID, scope.CompanyID, employeeID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(crud.Stringify(emp["user_id"])), nil
}

// sessionContext applies effective tenant/company scope for session handlers.
// When JWT/X-Company-ID omit company_id, scope is derived from payload company_id
// or the register's home company (same policy as ResolvePosRegisterContext).
func (s *DefaultService) sessionScopeContext(ctx context.Context, payload map[string]any) (context.Context, error) {
	resolved, err := s.ResolveScope(ctx, payload)
	if err != nil {
		return ctx, err
	}

	tenantID := resolved.TenantID
	companyID := resolved.CompanyID

	if companyID == "" {
		registerID := posSessionPayloadString(payload, "register_id")
		if registerID == "" {
			return ctx, tenant.MissingCompanyScopeError("cashiersession")
		}

		regData, err := s.Repo().Get(ctx, "Register", registerID)
		if err != nil {
			return nil, err
		}
		regTenant, _ := regData["tenant_id"].(string)
		regCompany, _ := regData["company_id"].(string)

		if !resolved.IsPlatformSuperUser() {
			allowed, aerr := s.companyAccess.CheckUserCompanyAccess(ctx, resolved.UserID, regCompany, regTenant)
			if aerr != nil {
				return ctx, apperr.Internal("check company access", aerr)
			}
			if !allowed {
				return ctx, apperr.Forbidden("company access denied")
			}
		}

		tenantID = regTenant
		companyID = regCompany
	}

	return tenant.WithScope(ctx, tenant.Scope{
		TenantID:         tenantID,
		CompanyID:        companyID,
		UserID:           resolved.UserID,
		Role:             resolved.Role,
		BaseRoleType:     resolved.BaseRoleType,
		EmployeeID:       resolved.EmployeeID,
		RoleID:           resolved.RoleID,
		Held:             resolved.Held,
		CustomerID:       resolved.CustomerID,
		SignupMode:       resolved.SignupMode,
		TillRegisterID:   resolved.TillRegisterID,
		ImpersonatorID:   resolved.ImpersonatorID,
		ImpersonatorRole: resolved.ImpersonatorRole,
	}), nil
}

func (s *DefaultService) callerCashierID(ctx context.Context) (string, error) {
	scope := tenant.FromContext(ctx)
	userID := strings.TrimSpace(scope.UserID)
	scopedEmp := strings.TrimSpace(scope.EmployeeID)
	if userID == "" {
		if scopedEmp != "" {
			return scopedEmp, nil
		}
		return "", apperr.Unauthorized("anonymous user cannot list sessions")
	}
	emp, err := s.hrLookup.FindEmployeeByUser(ctx, scope.TenantID, scope.CompanyID, userID)
	if err == nil {
		if id := strings.TrimSpace(crud.Stringify(emp["id"])); id != "" {
			return id, nil
		}
	} else if !apperr.IsNotFound(err) {
		return "", err
	}
	if scopedEmp != "" {
		fallback, ferr := s.hrLookup.GetEmployee(ctx, scope.TenantID, scope.CompanyID, scopedEmp)
		if ferr == nil && fallback != nil {
			linkedUser := strings.TrimSpace(crud.Stringify(fallback["user_id"]))
			if linkedUser == "" || linkedUser == userID {
				return scopedEmp, nil
			}
		} else if ferr != nil && !apperr.IsNotFound(ferr) {
			return "", ferr
		}
	}
	return "", apperr.Forbidden("not authorized to list sessions")
}

func (s *DefaultService) verifySessionOwnership(ctx context.Context, sessionID string) error {
	if s.canManageSessions(ctx) {
		return nil
	}
	if strings.TrimSpace(tenant.FromContext(ctx).UserID) == "" {
		return apperr.Unauthorized("anonymous user cannot own sessions")
	}
	session, err := s.Get(ctx, sessionID)
	if err != nil {
		return err
	}
	return s.verifyAssignedCashier(ctx, crud.Stringify(session["cashier_id"]))
}

func (s *DefaultService) verifyAssignedCashier(ctx context.Context, assignedCashierID string) error {
	scope := tenant.FromContext(ctx)
	userID := strings.TrimSpace(scope.UserID)
	if userID == "" {
		return apperr.Unauthorized("anonymous user cannot own sessions")
	}
	cashierID := strings.TrimSpace(assignedCashierID)
	if cashierID == "" {
		return apperr.Forbidden("session has no assigned cashier (unowned session)")
	}
	if cashierID == strings.TrimSpace(scope.EmployeeID) {
		return nil
	}
	owner, err := s.employeeUserID(ctx, cashierID)
	if err != nil {
		return err
	}
	if owner != "" && owner == userID {
		return nil
	}
	return apperr.Forbidden("not authorized to manage this session")
}
