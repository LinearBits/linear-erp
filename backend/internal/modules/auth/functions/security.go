package functions

import (
	"github.com/LinearBits/linear-erp/internal/modules/auth/access"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"

	"context"
	"net/http"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types" //nolint:depguard
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/stringutil"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// codeManagedByLinearBits is the error code of a credential tool used on ERP
// embedded in LinearBits.
const codeManagedByLinearBits apperr.Code = "managed_by_linearbits"

func errManagedByLinearBits() error {
	return &apperr.AppError{
		Code:      codeManagedByLinearBits,
		ErrorCode: apperr.ErrCodeConflict,
		Message:   "Sign-in is managed by this person's LinearBits account.",
		Status:    http.StatusConflict,
	}
}

func registerSecurityFunctions(registry *functions.Registry, d Deps) {
	functions.RegisterTyped(
		registry,
		"validatePermission",
		func(ctx context.Context, req types.ValidatePermissionRequest) (any, error) {
			req.Action = stringutil.FirstNonEmpty(req.Action, req.Permission)
			req.Resource = stringutil.FirstNonEmpty(req.Resource, req.ResourceID)
			return d.RBAC.ValidatePermission(ctx, req)
		},
		functions.WithPermission("role", platformauth.ActionView),
		functions.WithReadOnly(),
	)

	functions.RegisterTyped(
		registry,
		"verifyEmployeePIN",
		func(ctx context.Context, req types.VerifyEmployeePINRequest) (any, error) {
			return d.Credentials.VerifyEmployeePIN(ctx, req)
		},
		functions.WithPermission("pos", platformauth.ActionView),
	)

	functions.RegisterTyped(
		registry,
		"verifyManagerCredentials",
		func(ctx context.Context, req types.VerifyManagerCredentialsRequest) (any, error) {
			return d.Credentials.VerifyManagerCredentials(ctx, req)
		},
		functions.WithPermission("pos", platformauth.ActionView),
	)

	// An admin sends a reset link to a user they manage.
	functions.RegisterTyped(
		registry,
		"sendPasswordResetEmail",
		func(ctx context.Context, data managedUserPayload) (any, error) {
			if tenant.FromContext(ctx).DelegatedPlatformOperator {
				return nil, apperr.Forbidden("delegated platform operator cannot manage user passwords or resets")
			}
			if d.ManagedByLinearBits {
				return nil, errManagedByLinearBits()
			}
			if strings.TrimSpace(data.UserID) == "" {
				return nil, apperr.Validation("user_id is required")
			}
			targetUserID, err := access.RequireManagedUserTarget(ctx, data.UserID)
			if err != nil {
				return nil, err
			}
			// A reset link replaces the one the person may be waiting for and
			// tells them an administrator touched their sign-in: only for an
			// account the caller ranks above, as for a password reset.
			if err := d.Users.AssertCanManageCredentials(ctx, targetUserID); err != nil {
				return nil, err
			}
			userData, err := d.Users.GetUser(ctx, types.GetUserRequest{UserID: targetUserID})
			if err != nil {
				return nil, err
			}
			if err := d.Credentials.SendPasswordResetEmail(ctx, userData.Email, ""); err != nil {
				return nil, err
			}
			return map[string]any{"status": "sent"}, nil
		},
		functions.WithPermission("user", platformauth.ActionEdit),
	)

	// An admin sets another user's password (account-takeover grade, so
	// user:admin). Users change their own with changePassword, which asks for
	// the current one; reset links use resetPasswordWithToken.
	functions.RegisterTyped(
		registry,
		"resetUserPassword",
		func(ctx context.Context, data resetPasswordPayload) (any, error) {
			if tenant.FromContext(ctx).DelegatedPlatformOperator {
				return nil, apperr.Forbidden("delegated platform operator cannot manage user passwords or resets")
			}
			if d.ManagedByLinearBits {
				return nil, errManagedByLinearBits()
			}
			if strings.TrimSpace(data.UserID) == "" {
				return nil, apperr.Validation("user_id is required")
			}
			targetUserID, err := access.RequireManagedUserTarget(ctx, data.UserID)
			if err != nil {
				return nil, err
			}
			resolved, err := tenant.ResolveScope(ctx, "", "")
			if err != nil {
				return nil, err
			}
			if strings.EqualFold(strings.TrimSpace(targetUserID), strings.TrimSpace(resolved.UserID)) {
				return nil, apperr.Forbidden("change your own password with changePassword")
			}
			if _, err := d.Users.UpdateUser(ctx, targetUserID, types.UpdateUserRequest{Password: data.NewPassword}); err != nil {
				return nil, err
			}
			return map[string]any{"status": "ok"}, nil
		},
		functions.WithPermission("user", platformauth.ActionAdmin),
	)

	// Public forgot-password flow (anonymous, rate-limited via
	// defaultExpensiveFunctionLimits + AuthMiddleware whitelist).
	// Anti-enumeration: SendPasswordResetEmail silently succeeds for unknown
	// emails, and this handler always reports "sent".
	functions.RegisterTyped(
		registry,
		"requestPasswordReset",
		func(ctx context.Context, data struct {
			Email  string `json:"email"`
			AppURL string `json:"app_url,omitempty"`
		},
		) (any, error) {
			email := strings.TrimSpace(data.Email)
			if email == "" {
				return nil, apperr.Validation("email is required")
			}
			if err := d.Credentials.SendPasswordResetEmail(ctx, email, data.AppURL); err != nil {
				return nil, err
			}
			return map[string]any{"success": true, "status": "sent"}, nil
		},
		functions.WithAllowAll(),
	)

	// Public token-based reset (anonymous — the caller proves identity with
	// the emailed single-use token; sessions are revoked on success).
	functions.RegisterTyped(
		registry,
		"resetPasswordWithToken",
		func(ctx context.Context, data struct {
			Token       string `json:"token"`
			NewPassword string `json:"new_password"`
		},
		) (any, error) {
			if strings.TrimSpace(data.Token) == "" || strings.TrimSpace(data.NewPassword) == "" {
				return nil, apperr.Validation("token and new_password are required")
			}
			email, err := d.Credentials.ResetUserPasswordWithEmail(ctx, data.Token, data.NewPassword)
			if err != nil {
				return nil, err
			}
			// The address goes back so the sign-in page can be filled in: the
			// token proved its holder owns it.
			return map[string]any{"success": true, "status": "ok", "email": email}, nil
		},
		functions.WithAllowAll(),
	)

	// Public email-verification flow for self-signup accounts (anonymous,
	// rate-limited; the token in the emailed link proves ownership).
	functions.RegisterTyped(
		registry,
		"verifyEmail",
		func(ctx context.Context, data struct {
			Token string `json:"token"`
		},
		) (any, error) {
			if strings.TrimSpace(data.Token) == "" {
				return nil, apperr.Validation("token is required")
			}
			email, err := d.Credentials.VerifyEmail(ctx, data.Token)
			if err != nil {
				return nil, err
			}
			return map[string]any{"success": true, "status": "verified", "email": email}, nil
		},
		functions.WithAllowAll(),
	)

	functions.RegisterTyped(
		registry,
		"resendVerificationEmail",
		func(ctx context.Context, data struct {
			Email  string `json:"email"`
			AppURL string `json:"app_url,omitempty"`
		},
		) (any, error) {
			if strings.TrimSpace(data.Email) == "" {
				return nil, apperr.Validation("email is required")
			}
			if err := d.Credentials.ResendVerificationEmail(ctx, strings.TrimSpace(data.Email), data.AppURL); err != nil {
				return nil, err
			}
			// Anti-enumeration: identical response whether or not the account exists.
			return map[string]any{"success": true, "status": "sent"}, nil
		},
		functions.WithAllowAll(),
	)

	functions.RegisterTyped(
		registry,
		"validateSecurityAction",
		func(ctx context.Context, req types.ValidateSecurityActionRequest) (any, error) {
			req.UserID = stringutil.FirstNonEmpty(req.UserID, req.UserIDC)
			// Probing whether an *arbitrary* user may perform a
			// privileged action (void/refund/override) is a role-management
			// query, not something every employee:view holder may run.
			// Self-checks stay open; non-self targets require role:view.
			resolved, err := tenant.ResolveScope(ctx, "", "")
			if err != nil {
				return nil, err
			}
			callerID := strings.TrimSpace(resolved.UserID)
			targetID := strings.TrimSpace(req.UserID)
			if !resolved.Scope.IsPlatformSuperUser() &&
				targetID != "" &&
				!strings.EqualFold(targetID, callerID) {
				if _, err := platformauth.VerifyAccess(ctx, "role", platformauth.ActionView, "", ""); err != nil {
					return nil, err
				}
			}
			return d.RBAC.ValidateSecurityAction(ctx, req)
		},
		// Self-checks are any signed-in user's; others need role:view (above).
		functions.WithAllowAll(),
		functions.WithReadOnly(),
	)
}
