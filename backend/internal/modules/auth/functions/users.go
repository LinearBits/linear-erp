package functions

import (
	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func registerUserFunctions(registry *functions.Registry, d Deps) {
	type userIDPayload struct {
		UserID string `json:"user_id"`
	}
	type getUserPayload struct {
		UserID string `json:"user_id,omitempty"`
	}

	functions.RegisterTyped(registry, "getUsers", func(ctx context.Context, req types.GetUsersRequest) (any, error) {
		fillQueryFromFilters(&req.Query, req.Filters)
		result, err := d.Users.GetUsers(ctx, req)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"items": result.Items,
			"total": result.Total,
			"page":  result.Page,
			"size":  result.Size,
		}, nil
	}, functions.WithPermission("user", platformauth.ActionView), functions.WithReadOnly())

	functions.RegisterTyped(
		registry,
		"getPlatformUsers",
		func(ctx context.Context, req types.GetPlatformUsersRequest) (any, error) {
			fillQueryFromFilters(&req.Query, req.Filters)
			result, err := d.Users.GetPlatformUsers(ctx, req)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"items": result.Items,
				"total": result.Total,
				"page":  result.Page,
				"size":  result.Size,
			}, nil
		},
		functions.WithPermission("user", platformauth.ActionView),
		functions.WithReadOnly(),
	)

	// Every signed-in user reads their own account; anyone else's needs user:view.
	functions.RegisterTyped(registry, "getUser", func(ctx context.Context, data getUserPayload) (any, error) {
		targetUserID, err := access.RequireReadableUserTarget(ctx, data.UserID)
		if err != nil {
			return nil, err
		}
		return d.Users.GetUser(ctx, types.GetUserRequest{UserID: targetUserID})
	}, functions.WithAllowAll(), functions.WithReadOnly())

	functions.RegisterTyped(
		registry,
		"createUserWithDetails",
		func(ctx context.Context, req types.CreateUserWithDetailsRequest) (any, error) {
			req.RoleType = types.NamedRole(req.RoleType)
			req.Role = stringutil.FirstNonEmpty(types.NamedRole(req.Role), req.RoleType)
			pin := strings.TrimSpace(req.PosPin)
			pinCtx := ctx
			if pin != "" {
				var err error
				pinCtx, err = mayManageTillStaff(ctx, platformauth.ActionEdit)
				if err != nil {
					return nil, err
				}
				if err := validatePOSPinDigits(pin); err != nil {
					return nil, err
				}
			}
			user, err := d.Users.CreateUserWithDetails(ctx, req)
			if err != nil {
				return nil, err
			}
			pinSet := false
			if pin != "" && strings.TrimSpace(user.EmployeeID) != "" {
				if pinErr := d.Credentials.ChangeEmployeePINDirect(pinCtx, user.EmployeeID, "", pin); pinErr != nil {
					// Avoid leaving an orphaned user account behind if the PIN collides or fails policy.
					if delErr := d.Users.DeleteUser(ctx, user.ID); delErr != nil {
						logging.InfraEvent(ctx, slog.LevelWarn, "auth.users.pin_rollback_delete_failed",
							slog.String("user_id", user.ID),
							logging.ErrorAttr(delErr))
					}
					return nil, pinErr
				}
				pinSet = true
			}
			// No password chosen: the person is invited to set their own,
			// unless they sign in with their LinearBits account.
			setupEmailSent := false
			if strings.TrimSpace(req.Password) == "" && d.ManagedByLinearBits {
				logging.InfraEvent(ctx, slog.LevelInfo, "auth.users.setup_email_skipped",
					slog.String("reason", "managed_by_linearbits"),
					slog.String("user_id", user.ID))
			} else if strings.TrimSpace(req.Password) == "" {
				inviter := ""
				if caller, err := d.Users.GetUser(ctx, types.GetUserRequest{UserID: tenant.FromContext(ctx).UserID}); err == nil {
					inviter = caller.FullName
				}
				setupEmailSent, err = d.Credentials.SendAccountSetupEmail(ctx, user, inviter)
				if err != nil {
					return nil, err
				}
			}
			return map[string]any{"user": user, "setup_email_sent": setupEmailSent, "pin_set": pinSet}, nil
		},
		functions.WithPermission("user", platformauth.ActionCreate),
	)

	functions.RegisterTyped(registry, "updateUser", func(ctx context.Context, req types.UpdateUserRequest) (any, error) {
		req.Role = stringutil.FirstNonEmpty(req.Role, req.RoleType)
		if d.ManagedByLinearBits && strings.TrimSpace(req.Password) != "" {
			return nil, errManagedByLinearBits()
		}
		if normalizedRole := strings.ToLower(strings.TrimSpace(req.Role)); normalizedRole == "platform_admin" || normalizedRole == "setup_admin" {
			return nil, apperr.Forbidden("platform roles cannot be assigned via workspace user updates")
		}
		scope := tenant.FromContext(ctx)
		if scope.DelegatedPlatformOperator {
			if strings.TrimSpace(req.Email) != "" ||
				strings.TrimSpace(req.Password) != "" ||
				strings.TrimSpace(req.Role) != "" ||
				strings.TrimSpace(req.RoleType) != "" ||
				req.PosRole != nil ||
				req.EmployeeID != nil ||
				req.IsSystemUser != nil {
				return nil, apperr.Forbidden("delegated platform operators cannot change workspace user credentials, roles, or system flags")
			}
		}
		targetUserID, err := access.RequireManagedUserTarget(ctx, req.UserID)
		if err != nil {
			return nil, err
		}
		// Setting another user's password is the same takeover-grade action as
		// resetUserPassword and needs the same user:admin authority.
		if strings.TrimSpace(req.Password) != "" && targetUserID != scope.UserID {
			if _, err := platformauth.VerifyAccess(ctx, "user", platformauth.ActionAdmin, "", ""); err != nil {
				return nil, err
			}
		}
		user, err := d.Users.UpdateUser(ctx, targetUserID, req)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.Status) != "" && !platformauth.IsActiveUserStatus(req.Status) {
			platformauth.SignOutUserEverywhere(targetUserID)
		}
		return map[string]any{"user": user}, nil
	}, functions.WithPermission("user", platformauth.ActionEdit))

	functions.RegisterTyped(registry, "deleteUser", func(ctx context.Context, data userIDPayload) (any, error) {
		requestedUserID := strings.TrimSpace(data.UserID)
		if requestedUserID == "" {
			return nil, apperr.Validation("user_id is required")
		}
		targetUserID, err := access.RequireManagedUserTarget(ctx, requestedUserID)
		if err != nil {
			return nil, err
		}
		if err := d.Users.DeleteUser(ctx, targetUserID); err != nil {
			return nil, err
		}
		platformauth.SignOutUserEverywhere(targetUserID)
		return map[string]any{"deleted": true, "user_id": targetUserID}, nil
	}, functions.WithPermission("user", platformauth.ActionDelete),
		functions.WithLifecycle(functions.Lifecycle{Entity: "user", Verb: "delete", IDKey: "user_id"}))

	// An administrator turns off the authenticator of someone who lost it and
	// its recovery codes (credential-grade, so user:admin).
	functions.RegisterTyped(registry, "resetUserMFA", func(ctx context.Context, data userIDPayload) (any, error) {
		requestedUserID := strings.TrimSpace(data.UserID)
		if requestedUserID == "" {
			return nil, apperr.Validation("user_id is required")
		}
		targetUserID, err := access.RequireManagedUserTarget(ctx, requestedUserID)
		if err != nil {
			return nil, err
		}
		if err := d.Users.ResetUserMFA(ctx, targetUserID); err != nil {
			return nil, err
		}
		return map[string]any{"reset": true, "user_id": targetUserID}, nil
	}, functions.WithPermission("user", platformauth.ActionAdmin))

	functions.RegisterTyped(
		registry,
		"listCompanyUserSessions",
		func(ctx context.Context, req types.SessionDirectoryRequest) (any, error) {
			return d.Sessions.ListCompanyUserSessions(ctx, req)
		},
		functions.WithPermission("usersession", platformauth.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"revokeUserSessions",
		func(ctx context.Context, req types.RevokeUserSessionsRequest) (any, error) {
			return d.Sessions.RevokeUserSessions(ctx, req)
		},
		// Everyone may end their own sessions; ending another user's needs
		// accesscontrol:manage, checked by the service.
		functions.WithAllowAll(),
	)

	functions.RegisterTyped(
		registry,
		"getMySessions",
		func(ctx context.Context, _ struct{}) (any, error) {
			return d.Sessions.MySessions(ctx)
		},
		functions.WithAllowAll(),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"trackSession",
		func(ctx context.Context, payload trackSessionPayload) (any, error) {
			req := types.TrackSessionRequest{
				UserID:    strings.TrimSpace(payload.UserID),
				SessionID: strings.TrimSpace(payload.SessionID),
				Action:    payload.Action,
				TenantID:  strings.TrimSpace(payload.TenantID),
				CompanyID: strings.TrimSpace(payload.CompanyID),
				RoleType:  strings.TrimSpace(payload.RoleType),
				RoleID:    strings.TrimSpace(payload.RoleID),
				Location:  strings.TrimSpace(payload.Location),
				UserAgent: strings.TrimSpace(payload.UserAgent),
			}
			resolved, err := tenant.ResolveScope(ctx, req.TenantID, "")
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(resolved.TenantID) == "" {
				return nil, tenant.MissingTenantScopeError("trackSession")
			}
			if strings.TrimSpace(resolved.CompanyID) == "" {
				return nil, tenant.MissingCompanyScopeError("trackSession")
			}
			req.CompanyID = resolved.CompanyID
			if req.UserID != "" && req.UserID != strings.TrimSpace(resolved.UserID) {
				return nil, apperr.Forbidden("forbidden: a session can only be reported by its own account")
			}
			req.UserID = strings.TrimSpace(resolved.UserID)
			return d.Sessions.TrackSession(ctx, req)
		},
		functions.WithAllowAll(),
	)
}

func fillQueryFromFilters(query *string, filters any) {
	if *query != "" {
		return
	}
	if values, ok := filters.(map[string]any); ok {
		*query = conv.FirstString(values, "query")
	}
}
