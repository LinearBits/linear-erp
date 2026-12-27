package users

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	authrepo "github.com/LinearBits/linear-erp/internal/modules/auth/repository"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *Service) syncEmployeeUserLink(
	ctx context.Context,
	employeeID, userID, clearOnlyIfCurrent string,
) error {
	if strings.TrimSpace(employeeID) == "" {
		return nil
	}
	if strings.TrimSpace(userID) != "" {
		if err := s.employeeLinkAvailable(ctx, employeeID, userID); err != nil {
			return err
		}
	}
	if clearOnlyIfCurrent != "" {
		emp, err := s.getEmployeeRow(ctx, employeeID)
		if err != nil {
			if !apperr.IsNotFound(err) && !errors.Is(err, pgx.ErrNoRows) {
				s.logBestEffortSyncFailure(ctx, "employee_user_unlink_read", employeeID, clearOnlyIfCurrent, err)
			}
			return nil
		}
		current, _ := emp["user_id"].(string)
		if current != clearOnlyIfCurrent {
			return nil
		}
	}
	// verifySessionOwnership relies on this link (employees.user_id -> the
	// auth user), so a failure is returned: user creation rolls its
	// transaction back, user update logs it as best-effort. No user clears
	// the link (NULL: employees.user_id references users).
	var linked any
	if strings.TrimSpace(userID) != "" {
		linked = userID
	}
	payload := map[string]any{"user_id": linked}
	if _, err := s.crud.Update(ctx, "Employee", employeeID, payload); err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.employee_link.update_failed", "auth.service", "update_employee_user_id", err,
		)
	}
	return nil
}

func (s *Service) employeeLinkAvailable(ctx context.Context, employeeID, userID string) error {
	return authrepo.EnsureEmployeeLinkAvailable(ctx, s.hr, employeeID, userID)
}

func (s *Service) getEmployeeRow(ctx context.Context, employeeID string) (map[string]any, error) {
	scope := tenant.FromContext(ctx)
	return s.hr.GetEmployee(ctx, scope.TenantID, scope.CompanyID, employeeID)
}

// employmentStatusForUser is the employment status HR accepts for a user
// account status; ok is false when the account status says nothing about
// employment.
func employmentStatusForUser(userStatus string) (status string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(userStatus)) {
	case "active":
		return "active", true
	case "inactive", "suspended", "deactivated":
		return "inactive", true
	case "on_leave":
		return "on_leave", true
	case "terminated":
		return "terminated", true
	}
	return "", false
}

// syncEmployeeStatus carries a terminated account onto the linked employee.
// Only termination ends the employment: suspending or deactivating a login
// is an access decision, and making the employee inactive would drop them
// from payroll. Reactivating changes nothing either.
func (s *Service) syncEmployeeStatus(ctx context.Context, employeeID, userStatus string) {
	employeeID = strings.TrimSpace(employeeID)
	status, ok := employmentStatusForUser(userStatus)
	if employeeID == "" || !ok || status != "terminated" {
		return
	}
	employee, err := s.crud.Get(ctx, "Employee", employeeID)
	if err != nil && !apperr.IsNotFound(err) {
		s.logBestEffortSyncFailure(ctx, "employee_status_read", employeeID, status, err)
	}
	if err != nil || employee == nil {
		return
	}
	current := strings.ToLower(strings.TrimSpace(conv.AsString(employee["employment_status"])))
	switch {
	case current == status:
		return
	case current == "terminated" || current == "resigned":
		return
	case status == "active" && current != "inactive":
		return
	case status == "inactive" && current != "active" && current != "probation":
		return
	}
	if _, err := s.crud.Update(ctx, "Employee", employeeID, map[string]any{
		"employment_status": status,
	}); err != nil {
		s.logBestEffortSyncFailure(ctx, "employee_status", employeeID, status, err)
	}
}

// syncEmployeeProfile carries the account fields a save changed (name,
// mobile, position, badge, barcode, hire date) onto the linked employee.
// Unchanged fields are left alone: the employee record is HR's, and the
// account only mirrors it.
func (s *Service) syncEmployeeProfile(ctx context.Context, employeeID string, before, user *types.User) {
	if strings.TrimSpace(employeeID) == "" || before == nil || user == nil {
		return
	}
	changed := func(prev, next string) (string, bool) {
		next = strings.TrimSpace(next)
		return next, next != "" && next != strings.TrimSpace(prev)
	}
	payload := map[string]any{}
	if fullName, ok := changed(before.FullName, user.FullName); ok {
		payload["full_name"] = fullName
		firstName, lastName := stringutil.SplitName(fullName)
		if firstName != "" {
			payload["first_name"] = firstName
		}
		if lastName != "" {
			payload["last_name"] = lastName
		}
	}
	if phone, ok := changed(before.Mobile, user.Mobile); ok {
		payload["phone"] = phone
		payload["mobile"] = phone
	}
	if position, ok := changed(before.Position, user.Position); ok {
		payload["job_title"] = position
	}
	if badgeID, ok := changed(before.BadgeID, user.BadgeID); ok {
		payload["badge_id"] = badgeID
	}
	if barcode, ok := changed(before.Barcode, user.Barcode); ok {
		payload["barcode"] = barcode
	}
	if user.HireDate != nil && (before.HireDate == nil || !before.HireDate.Equal(*user.HireDate)) {
		payload["hire_date"] = user.HireDate.Format("2006-01-02")
	}
	if len(payload) == 0 {
		return
	}
	if _, err := s.crud.Update(ctx, "Employee", employeeID, payload); err != nil {
		s.logBestEffortSyncFailure(ctx, "employee_profile_sync", employeeID, user.ID, err)
	}
}

func (s *Service) logBestEffortSyncFailure(ctx context.Context, operation, employeeID, value string, err error) {
	logging.InfraEvent(
		ctx, slog.LevelWarn, "auth.best_effort_sync_failed",
		slog.String("operation", operation),
		slog.String("policy", "best_effort_non_blocking"),
		slog.String("employee_id", employeeID),
		slog.String("value", value),
		logging.ErrorAttr(err),
	)
}

func (s *Service) syncCustomerUserLink(ctx context.Context, customerID, userID string) error {
	if strings.TrimSpace(customerID) == "" {
		return nil
	}
	payload := map[string]any{"user_id": userID}
	if _, err := s.crud.Update(ctx, "Customer", customerID, payload); err != nil {
		s.logBestEffortSyncFailure(ctx, "customer_user_link", customerID, userID, err)
		return nil
	}
	return nil
}
