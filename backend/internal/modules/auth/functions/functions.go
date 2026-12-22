// Package functions registers the auth module's named RPC functions.
package functions

import (
	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

// Common Payload Structs used across functions

type getUserCompaniesPayload struct {
	UserID string `json:"user_id"`
}

type trackSessionPayload struct {
	UserID     string `json:"user_id"`
	EmployeeID string `json:"employee_id"`
	SessionID  string `json:"session_id"`
	Action     string `json:"action"`
	TenantID   string `json:"tenant_id"`
	CompanyID  string `json:"company_id"`
	RoleType   string `json:"role_type"`
	RoleID     string `json:"role_id"`
	Location   string `json:"location"`
	UserAgent  string `json:"user_agent"`
}

type resetPasswordPayload struct {
	UserID      string `json:"user_id"`
	NewPassword string `json:"new_password"`
}

type managedUserPayload struct {
	UserID string `json:"user_id"`
}

type pinChangePayload struct {
	UserID     string `json:"user_id"`
	EmployeeID string `json:"employee_id"`
	// OldPIN is the current PIN the till's change dialog collects.
	OldPIN string `json:"old_pin"`
	NewPIN string `json:"new_pin"`
	// Self changes the caller's own PIN: no employee:edit, the old PIN is
	// required instead.
	Self bool `json:"self"`
}

type tenantAdminAssignmentPayload struct {
	UserID    string `json:"user_id"`
	UserEmail string `json:"userEmail"`
	TenantID  string `json:"tenantId"`
}

type assignUserRolePayload struct {
	UserID       string  `json:"user_id"`
	RoleType     string  `json:"role_type"`
	RoleID       string  `json:"role_id"`
	TenantID     string  `json:"tenant_id"`
	CompanyID    string  `json:"company_id"`
	Scope        string  `json:"scope,omitempty"`
	IsActive     *bool   `json:"is_active,omitempty"`
	IsDefault    *bool   `json:"is_default,omitempty"`
	Status       *string `json:"status,omitempty"`
	ApprovalNote *string `json:"approval_note,omitempty"`
	ValidFrom    *string `json:"valid_from,omitempty"`
	ExpiresAt    *string `json:"expires_at,omitempty"`
	// WarehouseIDs limits the role to these branches; empty covers them all.
	WarehouseIDs []string `json:"warehouse_ids,omitempty"`
}

// RegisterFunctions registers all auth-module named functions.
func RegisterFunctions(registry *functions.Registry, d Deps) {
	registerUserFunctions(registry, d)
	registerEmployeeFunctions(registry, d)
	registerRoleFunctions(registry, d)
	registerCustomRoleFunctions(registry, d)
	registerSecurityFunctions(registry, d)
	registerSetupFunctions(registry, d)
}
