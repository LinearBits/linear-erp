package auth

import (
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

var authManifest = pluginkit.New("auth").
	Title("Authentication & Authorization").
	Description("User login, JWT sessions, MFA, OIDC/SSO, password management, roles and RBAC. A person can hold several roles in a company.").
	Core().
	Provides(
		pluginkit.Capability(plugincaps.CapAuthorization),
		pluginkit.Capability(plugincaps.CapUserLookup),
		pluginkit.Capability(plugincaps.CapUserWrite),
		pluginkit.Capability(plugincaps.CapOIDCConfig),
		pluginkit.Capability(plugincaps.CapAuthService),
		// Consolidated reports check their reader in every company they add up.
		pluginkit.Capability(plugincaps.CapCompanyActing),
	).
	Requires(
		pluginkit.Capability(plugincaps.CapSystemLookup),
	).
	Uses(
		pluginkit.Capability(plugincaps.CapHRLookup),
		// Employee names in the session directory and the POS credentials
		// a deleted account leaves on its employee record.
		pluginkit.Capability(plugincaps.CapHRAccounts),
		// A new POS PIN ends the lockout wrong ones led to.
		pluginkit.Capability(plugincaps.CapPOSPinLocks),
	).
	PermSet("user", "view", "create", "edit", "delete", "admin").
	PermSet("role").
	PermSet("userrole", "view").
	PermSet("usersession", "view").
	PermSet("accesscontrol", "view", "manage").
	Perm("employee", "view").
	Perm("pos", "view").
	EntityWithRestrictedFieldsAndListPolicy("user", "workspace_members", pluginkit.FlagTenantScoped|pluginkit.FlagGlobal|pluginkit.FlagDefaultActive, []string{
		"status", "employee_id", "must_change_password", "password", "password_hash", "password_reset_token", "invitation_token",
		// Who signs in with the account and what it opens: a rule of the
		// company may not fill these in either.
		"email", "user_id", "oidc_issuer", "oidc_subject", "linearbits_member", "is_platform_operator", "is_system", "is_active",
		"customer_id", "default_tenant_id", "default_company_id", "pos_only", "pos_role_tier", "developer_mode",
		"password_reset_expires", "invitation_expires",
	}, []string{"email"}, []string{"full_name"}).
	WithEntityLifecycle(nil, "active", []string{"email"}).
	// Accounts are written by createUserWithDetails, updateUser and deleteUser,
	// which check the caller's rank, the target's company, self-edits and the
	// last admin, and revoke sessions. A generic PATCH /entities/User/{id}
	// skipped all of that: a company admin could change the owner's email to
	// their own and reset the owner's password.
	WithEntityReadOnly().
	// createCustomRole and updateCustomRolePermissions own grants.
	// A generic save may still set the name.
	// A custom-role picker lists is_system_role=false only.
	EntityWithRestrictedFieldsAndListPolicy("role", "roles", pluginkit.FlagTenantScoped|pluginkit.FlagCompanyScoped|pluginkit.FlagGlobal|pluginkit.FlagArchivable|pluginkit.FlagDefaultActive, []string{
		"is_active", "base_role_type", "member_id", "user_id",
		"permissions", "is_system_role", "is_system", "page_access", "module_access", "restrictions",
		"data_scope", "field_permissions",
	}, []string{"is_system_role"}, nil).
	// The custom-role functions store grants through the entity repository,
	// which resolves only declared entities. role_permissions has no
	// company_id; a grant is read within its own tenant only.
	EntityWithPolicy("rolepermission", "role_permissions", pluginkit.FlagTenantScoped).
	WithEntityReadOnly().
	// user_roles links each workspace member via member_id and optional identity via user_id.
	EntityWithRestrictedFieldsAndListPolicy("userrole", "user_roles", pluginkit.FlagTenantScoped|pluginkit.FlagGlobal, []string{
		"is_active", "role_type", "member_id", "user_id",
		"role_id", "role_name", "base_role_type", "permissions", "status", "valid_from", "expires_at", "warehouse_ids", "is_default", "is_system",
	}, []string{
		"member_id", "is_active", "role_id", "role_type", "role_name", "base_role_type",
	}, nil).
	WithEntityReadOnly().
	// Seed owns role templates. A generic write cannot plant permissions
	// that createCustomRole and updateCustomRolePermissions grant.
	EntityWithPolicy("roletemplate", "role_templates", pluginkit.FlagStandardIsolation|pluginkit.FlagGlobal).
	WithEntityReadOnly().
	EntityWithListPolicy("usersession", "user_sessions", pluginkit.FlagTenantScoped|pluginkit.FlagCompanyScoped|pluginkit.FlagDefaultActive, []string{"user_id", "is_active"}, nil).
	WithEntityReadOnly().
	// One settings row per user (theme, notification choices, MFA settings).
	// The account save merges it. The row has no status. A generic or
	// workflow write cannot change it. The list filters by user.
	EntityWithListPolicy("userpreference", "user_preferences", pluginkit.FlagTenantScoped, []string{"user_id"}, nil).
	WithEntityReadOnly().
	Functions(
		"approveRoleChange",
		"assignSuperAdmin",
		"assignTenantAdmin",
		"assignUserRole",
		"assignUserRoles",
		"bulkUpdateUserRoles",
		"changeEmployeePIN",
		"createCustomRole",
		"createPosStaff",
		"createUserWithDetails",
		"deleteCustomRole",
		"deleteUser",
		"getAccessReview",
		"getCustomRolePermissions",
		"getMySessions",
		"getSignedAccessReview",
		"listBuiltInRoles",
		"listCompanyUserSessions",
		"listPermissionPairs",
		"listRoleAssignments",
		"listUserAccessSummaries",
		"getPlatformUsers",
		"getSetupAdminEligibility",
		"getUser",
		"getUserCompanies",
		"getUserRoles",
		"getUsers",
		"previewPermissionPairs",
		"requestPasswordReset",
		"removePermissionPair",
		"removePosStaff",
		"revokeUserSessions",
		"savePermissionPair",
		"signOffAccessReview",
		"revokeUserRole",
		"revokeUserRoles",
		"resendVerificationEmail",
		"resetPasswordWithToken",
		"updateUserRoleAssignment",
		"resetUserMFA",
		"resetUserPassword",
		"sendPasswordResetEmail",
		"setupAdmin",
		"trackSession",
		"updateCustomRolePermissions",
		"updatePosStaff",
		"updateUser",
		"validatePermission",
		"validateSecurityAction",
		"verifyEmail",
		"verifyEmployeePIN",
		"verifyManagerCredentials",
	).
	Routes("/auth").
	PublicRoutes(
		"/auth/login", "/auth/refresh", "/auth/session-logout",
		"/auth/mfa/enrollment/begin", "/auth/mfa/enrollment/confirm",
		"/auth/oidc/config", "/auth/oidc/callback", "/auth/oidc/mfa", "/auth/handoff/redeem",
		"/public-settings", "/demo-request",
	).
	PersonalData(personalData...).
	CustomerRecords(customerRecords...).
	Build()

func (m *AuthModule) Manifest() pluginkit.Manifest { return authManifest }

var _ pluginkit.Plugin = (*AuthModule)(nil)
