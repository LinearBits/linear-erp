package functions

import (
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/setupadmin"

	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func registerSetupFunctions(registry *functions.Registry, d Deps) {
	assignTenantAdminImpl := func(ctx context.Context, data tenantAdminAssignmentPayload) (any, error) {
		if tenant.FromContext(ctx).DelegatedPlatformOperator {
			return nil, apperr.Forbidden("delegated platform operators cannot assign tenant administrators")
		}
		target := strings.TrimSpace(data.UserID)
		if target == "" && strings.TrimSpace(data.UserEmail) != "" {
			usersResp, err := d.Users.GetUsers(ctx, types.GetUsersRequest{
				TenantID: strings.TrimSpace(data.TenantID),
				Query:    strings.TrimSpace(data.UserEmail),
				Page:     1,
				Size:     50,
			})
			if err == nil {
				for _, u := range usersResp.Items {
					if strings.EqualFold(strings.TrimSpace(u.Email), strings.TrimSpace(data.UserEmail)) {
						if u.ID != "" {
							target = u.ID
							break
						}
					}
				}
			}
		}
		if target == "" {
			if email := strings.TrimSpace(data.UserEmail); email != "" {
				return nil, apperr.NotFoundMsg("no user with email " + email + " in this tenant")
			}
			return nil, apperr.BadRequest("user_id or user_email is required")
		}
		return d.RBAC.AssignTenantAdmin(ctx, target)
	}
	functions.RegisterTyped(
		registry,
		"assignTenantAdmin",
		assignTenantAdminImpl,
		functions.WithPermission("user", platformauth.ActionEdit),
	)
	functions.RegisterTyped(
		registry,
		"assignSuperAdmin",
		assignTenantAdminImpl,
		functions.WithPermission("user", platformauth.ActionEdit),
	)

	functions.RegisterTyped(registry, "getSetupAdminEligibility", func(ctx context.Context, _ struct{}) (any, error) {
		allowed := setupadmin.Enabled()
		return map[string]any{"allowed": allowed}, nil
	}, functions.WithAllowAll(), functions.WithReadOnly())

	functions.RegisterTyped(registry, "setupAdmin", func(ctx context.Context, _ struct{}) (any, error) {
		if !setupadmin.Enabled() {
			return nil, apperr.Forbidden("setup admin is disabled")
		}
		resolved, err := tenant.ResolveScope(ctx, "", "")
		if err != nil || resolved.UserID == "" {
			return nil, apperr.Unauthorized("user_id required")
		}
		return d.RBAC.BootstrapAssignTenantAdmin(ctx, resolved.UserID)
	}, functions.WithAllowAll())
}
