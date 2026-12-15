package plugincaps

import (
	"context"
	"errors"
)

// ---------------------------------------------------------------------------
// users.lookup
// ---------------------------------------------------------------------------

// UserLookupPort provides cross-domain read/write access to User data.
// It abstracts away domainrepo.UserRepository for modules like POS Session, System, and Invitations.
type UserLookupPort interface {
	FindByID(ctx context.Context, id string) (map[string]any, error)
	FindByEmail(ctx context.Context, email string) (map[string]any, error)
	GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error)
	GetCompanyTenantID(ctx context.Context, companyID string) (string, error)
	GetRoleForCompany(ctx context.Context, userID, companyID string) (string, error)
}

// ---------------------------------------------------------------------------
// users.write
// ---------------------------------------------------------------------------

// UserWriteInfo is the portable user record for invitation and access mutations.
type UserWriteInfo struct {
	ID               string `json:"id"`
	TenantID         string `json:"tenant_id"`
	Email            string `json:"email"`
	FullName         string `json:"full_name"`
	Status           string `json:"status"`
	IsVerified       *bool  `json:"is_verified,omitempty"`
	DefaultCompanyID string `json:"default_company_id,omitempty"`
	RoleType         string `json:"role_type,omitempty"`
}

// UserCompanyAccessWrite grants a user access to a company with a role.
type UserCompanyAccessWrite struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	CompanyID string `json:"company_id"`
	RoleType  string `json:"role_type"`
}

// UserCreateInput is the portable create-user payload for invitation acceptance
// and other cross-module user provisioning without importing auth.
type UserCreateInput struct {
	Email, Password, TenantID, CompanyID, FullName, Role string
	// LinearBitsMember creates a LinearBits member's account in the tenant:
	// no password, signed in to through LinearBits.
	LinearBitsMember bool
	// EmailVerified, when set, records whether the invitee proved the email
	// (users.is_verified): false holds password sign-in until the emailed
	// confirmation link is opened.
	EmailVerified *bool
}

// ErrUserNotFound is returned by UserWritePort lookups for an unknown user.
var ErrUserNotFound = errors.New("user not found")

// UserWritePort exposes invitation-scoped user reads and writes without importing auth.
type UserWritePort interface {
	FindByEmail(ctx context.Context, email string) (*UserWriteInfo, error)
	FindByIDForAuth(ctx context.Context, id string) (*UserWriteInfo, error)
	AddCompanyAccess(ctx context.Context, access UserCompanyAccessWrite) error
	GetCompanyTenantID(ctx context.Context, companyID string) (string, error)
	GetCompanyDisplayName(ctx context.Context, companyID string) (string, error)
	CreateUser(ctx context.Context, input UserCreateInput) (*UserWriteInfo, error)
	// VerifyPassword checks the current password of the account registered
	// to email, under the login lockout.
	VerifyPassword(ctx context.Context, email, password string) error
	// IsCompanyMember reports whether the user holds an active role in the
	// company.
	IsCompanyMember(ctx context.Context, userID, companyID string) (bool, error)
	// SyncEmployeeLoginStatus carries an employee's new employment status onto
	// the user account linked to the employee: a leaver's, an inactive or an
	// on-leave employee's login is deactivated and signed out, a returning
	// employee's reactivated. A no-op when no account is linked.
	SyncEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error
}
