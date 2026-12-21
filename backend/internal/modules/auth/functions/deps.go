package functions

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/auth/types"
)

// Users is the user and employee management the functions call (auth/users).
type Users interface {
	GetUsers(ctx context.Context, req types.GetUsersRequest) (types.GetUsersResponse, error)
	GetPlatformUsers(ctx context.Context, req types.GetPlatformUsersRequest) (types.GetUsersResponse, error)
	GetUser(ctx context.Context, req types.GetUserRequest) (types.UserRecord, error)
	CreateUserWithDetails(ctx context.Context, req types.CreateUserWithDetailsRequest) (*types.User, error)
	// CreatePosStaff calls setPIN in the transaction that creates the employee.
	CreatePosStaff(ctx context.Context, req types.CreatePosStaffRequest, setPIN func(ctx context.Context, employeeID string) error) (*types.CreatePosStaffResponse, error)
	UpdatePosStaff(ctx context.Context, req types.UpdatePosStaffRequest) (*types.CreatePosStaffResponse, error)
	RemovePosStaff(ctx context.Context, req types.RemovePosStaffRequest) error
	UpdateUser(ctx context.Context, userID string, req types.UpdateUserRequest) (*types.User, error)
	DeleteUser(ctx context.Context, userID string) error
	ResetUserMFA(ctx context.Context, userID string) error
	// AssertCanManageCredentials refuses an account the caller does not rank
	// strictly above (their own passes).
	AssertCanManageCredentials(ctx context.Context, userID string) error
	GetUserCompanies(ctx context.Context, userID string) ([]types.UserCompanyRecord, error)
}

// Credentials is the password, email token, PIN and badge handling the
// functions call (auth/credentials).
type Credentials interface {
	ChangeEmployeePIN(ctx context.Context, userID, currentPIN, newPIN string) error
	ChangeEmployeePINDirect(ctx context.Context, employeeID, currentPIN, newPIN string) error
	ChangeOwnPIN(ctx context.Context, currentPIN, newPIN string) error
	VerifyEmployeePIN(ctx context.Context, req types.VerifyEmployeePINRequest) (types.AuthActionResponse, error)
	VerifyManagerCredentials(ctx context.Context, req types.VerifyManagerCredentialsRequest) (types.AuthActionResponse, error)
	SendPasswordResetEmail(ctx context.Context, email, appURLOverride string) error
	SendAccountSetupEmail(ctx context.Context, user *types.User, inviterName string) (bool, error)
	ResetUserPassword(ctx context.Context, resetToken, newPassword string) error
	// ResetUserPasswordWithEmail also returns the address whose password was set.
	ResetUserPasswordWithEmail(ctx context.Context, resetToken, newPassword string) (string, error)
	VerifyEmail(ctx context.Context, token string) (string, error)
	ResendVerificationEmail(ctx context.Context, email, appURLOverride string) error
}

// RBAC is the role assignment, permission check and custom role handling the
// functions call (auth/rbac).
type RBAC interface {
	ListUserAccessSummaries(ctx context.Context, req types.UserAccessSummaryRequest) (types.UserAccessSummaryResponse, error)
	ListRoleAssignments(ctx context.Context, req types.RoleAssignmentDirectoryRequest) (types.RoleAssignmentDirectoryResponse, error)
	GetUserRoles(ctx context.Context, req types.GetUserRolesRequest) ([]types.UserRoleRecord, error)
	BulkUpdateUserRoles(ctx context.Context, req types.BulkUpdateUserRolesRequest) (types.AuthActionResponse, error)
	AssignUserRole(ctx context.Context, req types.AssignUserRoleRequest) (types.AuthActionResponse, error)
	AssignUserRoles(ctx context.Context, req types.AssignUserRolesRequest) (types.AuthActionResponse, error)
	UpdateUserRoleAssignment(ctx context.Context, req types.UpdateUserRoleAssignmentRequest) (types.AuthActionResponse, error)
	RevokeUserRole(ctx context.Context, req types.RevokeUserRoleRequest) (types.AuthActionResponse, error)
	RevokeUserRoles(ctx context.Context, req types.RevokeUserRolesRequest) (types.AuthActionResponse, error)
	CheckRoleSwitchRateLimit(ctx context.Context, req types.CheckRoleSwitchRateLimitRequest) (types.AuthActionResponse, error)
	FindActiveUserRole(ctx context.Context, userID, tenantID, companyID, roleType string) (map[string]any, error)
	ValidatePermission(ctx context.Context, req types.ValidatePermissionRequest) (types.AuthActionResponse, error)
	ValidateSecurityAction(ctx context.Context, req types.ValidateSecurityActionRequest) (types.AuthActionResponse, error)
	AssignTenantAdmin(ctx context.Context, userID string) (types.AuthActionResponse, error)
	BootstrapAssignTenantAdmin(ctx context.Context, userID string) (types.AuthActionResponse, error)
	CreateCustomRole(ctx context.Context, req types.CreateCustomRoleRequest) (*types.CustomRoleResponse, error)
	UpdateCustomRolePermissions(ctx context.Context, req types.UpdateCustomRolePermissionsRequest) (*types.CustomRoleResponse, error)
	GetCustomRolePermissions(ctx context.Context, roleID string) (*types.CustomRoleResponse, error)
	DeleteCustomRole(ctx context.Context, roleID string) error
}

// Sessions is the session tracking and revocation the functions call
// (auth/session).
type Sessions interface {
	TrackSession(ctx context.Context, req types.TrackSessionRequest) (types.AuthActionResponse, error)
	RevokeUserSessions(ctx context.Context, req types.RevokeUserSessionsRequest) (types.AuthActionResponse, error)
	MySessions(ctx context.Context) (types.AuthActionResponse, error)
	ListCompanyUserSessions(ctx context.Context, req types.SessionDirectoryRequest) (types.SessionDirectoryResponse, error)
}

// Deps are the services the functions call.
type Deps struct {
	Users       Users
	Credentials Credentials
	RBAC        RBAC
	Sessions    Sessions
	// ManagedByLinearBits is set when ERP runs embedded in LinearBits: people
	// sign in with their LinearBits account, so ERP holds no password to
	// reset, set, or send a set-up link for.
	ManagedByLinearBits bool
}
