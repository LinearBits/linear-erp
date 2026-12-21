package types

import (
	"errors"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Sentinel errors returned by the auth services. Compare with errors.Is.
var (
	ErrUserNotFound          = plugincaps.ErrUserNotFound
	ErrInvalidCredentials    = apperr.Unauthorized("invalid email or password")
	ErrWorkspaceRequired     = apperr.Validation("workspace subdomain is required")
	ErrWorkspaceNotFound     = apperr.NotFoundMsg("workspace not found").WithErrorCode(apperr.ErrCodeWorkspaceNotFound)
	ErrWorkspaceAccessDenied = apperr.Forbidden("you do not have access to this workspace").WithErrorCode(apperr.ErrCodeWorkspaceNotFound)
	ErrUserSuspended         = apperr.Forbidden("user account is suspended")
	// ErrWorkspaceSuspended / ErrWorkspaceDeleted refuse sign-in (and token
	// refresh) to a tenant the platform turned off or removed.
	ErrWorkspaceSuspended = apperr.Forbidden("this workspace is suspended; contact support to reactivate it").WithErrorCode(apperr.ErrCodeWorkspaceInactive)
	ErrWorkspaceDeleted   = apperr.Forbidden("this workspace has been deleted").WithErrorCode(apperr.ErrCodeWorkspaceInactive)
	// ErrUserDeactivated refuses sign-in to an account an administrator turned
	// off. Only returned after the password matched, so it reveals nothing.
	ErrUserDeactivated = apperr.Forbidden("this account is deactivated; ask your administrator to reactivate it")
	// ErrWrongWorkspace refuses sign-in on another workspace's address. Like
	// ErrUserDeactivated it is only returned after the password matched.
	ErrWrongWorkspace       = apperr.Forbidden("this account belongs to a different workspace; sign in at your own workspace address")
	ErrEmailTaken           = apperr.Conflict("this email address is not available")
	ErrEmployeeLinkConflict = apperr.Conflict("employee is already linked to another user")
	ErrCannotAssignRole     = apperr.Forbidden("you can only give people roles below your own; ask somebody with a higher role")
	ErrRefreshReuse         = apperr.UnauthorizedWithCode(
		apperr.ErrCodeTokenExpired,
		"refresh token was already used; session revoked",
	)
	// ErrEmailNotVerified refuses login for self-signup accounts that have not
	// confirmed their email yet (users.is_verified explicitly false).
	ErrEmailNotVerified = apperr.Unauthorized(
		"please verify your email address — check your inbox for the confirmation link",
	)
	// ErrMFARequired indicates valid credentials but an MFA step is still required.
	ErrMFARequired = errors.New("mfa required")
)
