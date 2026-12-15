// Package authhttp serves the auth module's HTTP endpoints: login, refresh,
// logout, MFA, OIDC, the current user and company and role switching.
package authhttp

import (
	"context"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/auth/session"
	authtypes "github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

// Sessions signs users in and out and manages their tokens (auth/session).
type Sessions interface {
	LoginFailureCount(ctx context.Context, email string) int
	Login(
		ctx context.Context,
		email, password, tenantWorkspace, expectedTenantID string,
		opts ...authtypes.LoginOptions,
	) (*authtypes.LoginResult, error)
	LoginWithVerifiedEmail(ctx context.Context, email, tenantWorkspace, expectedTenantID string) (*authtypes.LoginResult, error)
	LoginWithOIDCIdentity(
		ctx context.Context,
		identity session.OIDCIdentity,
		tenantWorkspace, expectedTenantID string,
		opts ...authtypes.LoginOptions,
	) (*authtypes.LoginResult, error)
	// Logout ends the caller's own sign-in (sessionID, or the one refreshToken
	// belongs to); the user's other sessions stay signed in.
	Logout(ctx context.Context, userID, sessionID, refreshToken string) error
	LogoutWithRefreshToken(ctx context.Context, refreshToken string) error
	RefreshWithToken(ctx context.Context, refreshToken, expectedTenantID string) (*authtypes.LoginResult, error)
	IssueRefreshSession(ctx context.Context, userID, tenantID, companyID, sessionID string) (refreshToken string, expiresIn time.Duration, err error)
	SwitchCompany(ctx context.Context, companyID string) (*authtypes.LoginResult, error)
	SwitchActiveRole(ctx context.Context, roleType string) (*authtypes.LoginResult, error)
	WorkspaceDisplayName(ctx context.Context, tenantWorkspace string) string
	ResolveSessionIdleTimeout(ctx context.Context, role string) authtypes.SessionIdlePolicy
	RevokeAllTenantTokens(ctx context.Context, tenantID string) (int, error)
}

// MFA enrolls and removes authenticator apps (auth/mfa).
type MFA interface {
	Status(ctx context.Context, userID string) (*authtypes.MFAEnrollmentStatus, error)
	Begin(ctx context.Context, userID string) (*authtypes.MFAEnrollmentBeginResponse, error)
	Confirm(ctx context.Context, userID, code string) (*authtypes.MFAEnrollmentStatus, error)
	Disable(ctx context.Context, userID, code string) (*authtypes.MFAEnrollmentStatus, error)
	RegenerateRecoveryCodes(ctx context.Context, userID, code string) (*authtypes.MFAEnrollmentStatus, error)
	BeginLogin(ctx context.Context, enrollmentToken string) (*authtypes.MFAEnrollmentBeginResponse, error)
	ConfirmLogin(ctx context.Context, enrollmentToken, code string) (*authtypes.MFAEnrollmentStatus, error)
}

// Users reads and updates user accounts (auth/users).
type Users interface {
	GetCurrentUser(ctx context.Context, userID string) (*authtypes.User, error)
	UpdateCurrentUser(ctx context.Context, userID string, req authtypes.UpdateCurrentUserRequest) (*authtypes.User, error)
	SetDeveloperMode(ctx context.Context, userID string, enabled bool) error
}

// Credentials changes passwords (auth/credentials).
type Credentials interface {
	ChangePassword(ctx context.Context, userID, oldPassword, newPassword string) error
}

// Deps are the services the handlers call.
type Deps struct {
	Sessions    Sessions
	MFA         MFA
	Users       Users
	Credentials Credentials
}
