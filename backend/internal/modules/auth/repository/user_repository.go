package repository

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// UserRepository defines persistence for users and user-company access.
// Implemented by adapters/repository.UserRepository.
type UserRepository interface {
	FindByEmail(ctx context.Context, email string) (*types.User, error)
	FindByOIDCSubject(ctx context.Context, issuer, subject string) (*types.User, error)
	LinkOIDCIdentity(ctx context.Context, userID, issuer, subject string) error
	FindByID(ctx context.Context, id string) (*types.User, error)
	FindByEmployeeID(ctx context.Context, employeeID string) (*types.User, error)
	// FindByIDForAuth loads by id without tenant filter — use only when id comes from auth claims (e.g. /auth/me).
	FindByIDForAuth(ctx context.Context, id string) (*types.User, error)
	Create(ctx context.Context, u *types.User) error
	// Update stores u's profile and settings, not its password or status.
	Update(ctx context.Context, u *types.User) error
	// UpdateStatus stores u's status.
	UpdateStatus(ctx context.Context, u *types.User) error
	// DeleteIdentity deletes the account and the rows only it owns; history
	// that names the user keeps its row with the reference cleared.
	DeleteIdentity(ctx context.Context, u *types.User) error
	// HasOtherActiveAdmin reports whether an active account other than userID
	// holds a tenant or company admin role in tenantID; with tenantWide, only
	// a workspace-wide admin role (tenant_admin, owner, admin) counts.
	HasOtherActiveAdmin(ctx context.Context, tenantID, userID string, tenantWide bool) (bool, error)
	// UpdatePassword stores u's password hash and clears must_change_password.
	UpdatePassword(ctx context.Context, u *types.User) error
	UpdateLastLogin(ctx context.Context, id string) error
	// UpdateMeProfile updates display name and onboarding flags on the users row (PATCH /auth/me).
	UpdateMeProfile(
		ctx context.Context,
		userID string,
		displayName string,
		firstTimeExperienceDismissed, onboardingCompleted, onboardingSkipped, onboardingChecklistDismissed *bool,
	) error
	GetCompanyAccess(ctx context.Context, userID string) ([]types.UserCompanyAccess, error)
	AddCompanyAccess(ctx context.Context, a *types.UserCompanyAccess) error
	ListByTenant(ctx context.Context, tenantID string, limit, offset int) ([]types.User, int64, error)
	// ListUsers lists the tenant's users by filter (company membership, a
	// search on email or name, a status), newest first, with the total.
	ListUsers(ctx context.Context, filter types.UserListFilter) ([]types.User, int64, error)
	// ListByTenantForCompany lists users in the tenant associated with the given company
	// (an effective user_roles row for that company, or a tenant-wide one).
	// Pass empty companyID to behave like ListByTenant (all non-deleted users in tenant).
	ListByTenantForCompany(
		ctx context.Context,
		tenantID, companyID string,
		limit, offset int,
	) ([]types.User, int64, error)
	// GetEffectiveRoleForUser returns the highest-privilege role for the user from user_roles (member_id) only.
	GetEffectiveRoleForUser(ctx context.Context, userID string) (string, error)
	// GetEffectiveRolesForUser returns the types of all of them, strongest first.
	GetEffectiveRolesForUser(ctx context.Context, userID string) ([]string, error)
	// GetResolvedRoleIdentity returns the full role identity (role_type, base_role_type, company_id, role_id)
	// for enriched JWT claims. Returns nil when no active role is found.
	GetResolvedRoleIdentity(ctx context.Context, userID string) (*ResolvedRoleIdentity, error)
	// UserHasActiveRoleForCompany reports whether the user has an active non-deleted user_roles row for company_id.
	UserHasActiveRoleForCompany(ctx context.Context, userID, companyID string) (bool, error)
	// GetRoleForCompany returns the role identity for a specific user + company combination.
	// Used by switch-company to issue a correctly scoped token.
	GetRoleForCompany(ctx context.Context, userID, companyID string) (*ResolvedRoleIdentity, error)
	// GetRolesForCompany returns every role the user acts under there,
	// strongest first, the ones covering every company included.
	GetRolesForCompany(ctx context.Context, userID, companyID string) ([]plugincaps.CompanyRole, error)
	// ResolveTenantForUser returns the tenant_id from the user's most recent active user_roles record.
	// Used as a fallback when the user row itself has a NULL tenant_id.
	ResolveTenantForUser(ctx context.Context, userID string) (string, error)
	// GetCompanyTenantID returns the tenant_id for a given company.
	// Used by switch-company to verify the target company belongs to the caller's tenant.
	GetCompanyTenantID(ctx context.Context, companyID string) (string, error)
	// GetCompanyDisplayName returns the display name for a company (empty when not found).
	GetCompanyDisplayName(ctx context.Context, companyID string) (string, error)
	// GetTenantMFAEnforcement returns the tenant's sign-in MFA policy ("off",
	// "admins" or "all"; "off" for an unknown tenant).
	GetTenantMFAEnforcement(ctx context.Context, tenantID string) (string, error)
	// GetTenantLifecycle is "active", "suspended" or "deleted" ("" when the
	// tenant does not exist).
	GetTenantLifecycle(ctx context.Context, tenantID string) (string, error)
	// SetDeveloperMode toggles developer_mode for the authenticated user row.
	SetDeveloperMode(ctx context.Context, userID string, enabled bool) error
	// GetUserCompaniesForJWT returns the list of companies the user can access,
	// suitable for embedding in JWT claims.
	GetUserCompaniesForJWT(ctx context.Context, userID string) ([]claims.CompanyClaim, error)
	// Upsert inserts or updates a user by id (idempotent, used by seed).
	Upsert(ctx context.Context, u *types.User) error

	// GetUserPreferences loads persisted UI/app preferences for a user.
	GetUserPreferences(ctx context.Context, tenantID, userID string) (*types.UserPreferences, error)
	// MergeUserPreferences upserts preference JSON columns with shallow jsonb merge per field.
	MergeUserPreferences(
		ctx context.Context,
		tenantID, userID string,
		patch types.UserPreferencesPatch,
	) (*types.UserPreferences, error)
	// SeedUserPreferencesFromUser copies preference columns from users into user_preferences (no-op if row exists).
	SeedUserPreferencesFromUser(ctx context.Context, tenantID, userID string, u *types.User) error
}

// ResolvedRoleIdentity holds the full role context resolved from user_roles,
// used to populate enriched JWT claims. Its own fields are the strongest role.
type ResolvedRoleIdentity struct {
	RoleType     string
	BaseRoleType string
	CompanyID    string
	RoleID       string
	// WarehouseIDs limits this role to these branches; empty means all.
	WarehouseIDs []string
	// Others are the further roles held there, strongest first.
	Others []tenant.RoleGrant
}

// Grants are all the roles of the identity, strongest first.
func (ri *ResolvedRoleIdentity) Grants() []tenant.RoleGrant {
	if ri == nil {
		return nil
	}
	main := tenant.RoleGrant{Role: ri.RoleType, RoleID: ri.RoleID, BaseRoleType: ri.BaseRoleType, WarehouseIDs: ri.WarehouseIDs}
	return tenant.GrantsIn(main, ri.Others, ri.CompanyID)
}
