package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// EnsureEmployeeLinkAvailable rejects linking userID to an employee that is
// not visible in the caller's company or is already linked to another user.
func EnsureEmployeeLinkAvailable(ctx context.Context, hr plugincaps.HRLookupPort, employeeID, userID string) error {
	employeeID = strings.TrimSpace(employeeID)
	userID = strings.TrimSpace(userID)
	if employeeID == "" || userID == "" {
		return nil
	}
	scope := tenant.FromContext(ctx)
	emp, err := hr.GetEmployee(ctx, scope.TenantID, scope.CompanyID, employeeID)
	if err != nil {
		// The lookup is company-scoped. Not found or forbidden means the id
		// does not exist or belongs to a company the caller cannot see, and
		// users_employee_id_fkey only checks that employees.id exists
		// anywhere, so the link must be rejected.
		if apperr.IsNotFound(err) || apperr.IsForbidden(err) || errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("employee", employeeID)
		}
		return logging.LogInfraErrorAndReturn(
			ctx, "auth.employee_link.validate_failed", "auth.service", "get_employee_row", err,
		)
	}
	if scope.TenantID != "" {
		if empTenant := strings.TrimSpace(conv.AsString(emp["tenant_id"])); empTenant != "" && empTenant != scope.TenantID {
			return apperr.NotFound("employee", employeeID)
		}
	}
	if scope.CompanyID != "" {
		if empCompany := strings.TrimSpace(conv.AsString(emp["company_id"])); empCompany != "" && empCompany != scope.CompanyID {
			return apperr.NotFound("employee", employeeID)
		}
	}
	if linked := strings.TrimSpace(conv.AsString(emp["user_id"])); linked != "" && linked != userID {
		return types.ErrEmployeeLinkConflict
	}
	return nil
}
