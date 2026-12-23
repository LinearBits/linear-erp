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
	GetCompanyTenantID(ctx context.Context, companyID string) (string, error)
	// GetRolesForCompany returns every role the user acts under in the company,
	// strongest first, the ones covering every company included.
	GetRolesForCompany(ctx context.Context, userID, companyID string) ([]CompanyRole, error)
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
	// RoleID names a custom role; empty for a built-in one.
	RoleID string `json:"role_id,omitempty"`
	// WarehouseIDs limits the role to these branches; empty covers them all.
	WarehouseIDs []string `json:"warehouse_ids,omitempty"`
}

// CompanyRole is one role of a person in a company. RoleType is the
// built-in role, or the one a custom role (RoleID) is based on.
type CompanyRole struct {
	RoleType     string   `json:"role_type"`
	RoleID       string   `json:"role_id,omitempty"`
	RoleName     string   `json:"role_name,omitempty"`
	WarehouseIDs []string `json:"warehouse_ids,omitempty"`
}

// UserCreateInput is the portable create-user payload for invitation acceptance
// and other cross-module user provisioning without importing auth.
type UserCreateInput struct {
	Email, Password, TenantID, CompanyID, FullName, Role string
	// Roles, when set, are given in CompanyID instead of Role.
	Roles []CompanyRole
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
	// CheckRolesToGive refuses roles the caller of ctx may not give in
	// companyID: one at or above their own rank, one granting what they do not
	// hold, one reaching branches theirs does not, or one that is not a company
	// role. It returns the roles as they are to be stored, strongest first and
	// each once.
	CheckRolesToGive(ctx context.Context, companyID string, roles []CompanyRole) ([]CompanyRole, error)
	// SyncEmployeeLoginStatus carries an employee's new employment status onto
	// the user account linked to the employee: a leaver's, an inactive or an
	// on-leave employee's login is deactivated and signed out, a returning
	// employee's reactivated. A no-op when no account is linked.
	SyncEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error
	// CheckEmployeeLoginStatus is SyncEmployeeLoginStatus without the change:
	// it refuses a caller who may not make it now. For a change a job carries
	// out later on nobody's behalf.
	CheckEmployeeLoginStatus(ctx context.Context, employeeID, employmentStatus string) error
}
