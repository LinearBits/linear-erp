package interviewcanvas

import (
	"context"
	"net/http"

	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const interviewPermissionResource = "jobapplication"

// toReadDTO hides the guest credential from callers who cannot share the room.
func (h *Handler) toReadDTO(row *SessionRow, canShare bool) *SessionDTO {
	dto := toDTO(row)
	if !canShare {
		dto.GuestToken = ""
	}
	return dto
}

func (h *Handler) requirePermission(action string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := h.authz.CheckPermission(r.Context(), interviewPermissionResource, action); err != nil {
				platformhttp.RespondError(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (h *Handler) authorizeInterviewer(ctx context.Context, caller *claims.Claims, sessionTenant, sessionCompany string) (context.Context, error) {
	if caller == nil || caller.UserID == "" || caller.Role == "candidate" {
		return ctx, apperr.Forbidden("a staff account is required to facilitate interviews")
	}
	if caller.TenantID == "" || caller.TenantID != sessionTenant {
		return ctx, apperr.Forbidden("tenant does not match interview session")
	}
	if caller.CompanyID != sessionCompany {
		return ctx, apperr.Forbidden("company does not match interview session")
	}
	if h.companyAccess != nil && sessionCompany != "" {
		allowed, cerr := h.companyAccess(ctx, caller.UserID, sessionCompany, sessionTenant)
		if cerr != nil {
			return ctx, apperr.ServiceUnavailable("authorization service temporarily unavailable")
		}
		if !allowed {
			return ctx, apperr.Forbidden("access denied")
		}
	}
	ctx = platformhttp.WithAuthenticatedClaimsContext(ctx, caller)
	ctx = tenant.WithScope(ctx, tenant.Scope{
		TenantID: caller.TenantID, CompanyID: caller.CompanyID, UserID: caller.UserID,
		Role: caller.Role, RoleID: caller.RoleID, BaseRoleType: caller.BaseRoleType,
		EmployeeID: caller.EmployeeID, CustomerID: caller.CustomerID,
		Held: tenant.Held(caller.WarehouseIDs, caller.OtherRoles),
	})
	if err := h.authz.CheckPermission(ctx, interviewPermissionResource, plugincaps.ActionEdit); err != nil {
		return ctx, err
	}
	return ctx, nil
}
