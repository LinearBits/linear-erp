package types

// CustomRolePermissionEntry represents a single resource+action grant.
type CustomRolePermissionEntry struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
	Granted  bool   `json:"granted"`
}

// CreateCustomRoleRequest is the payload for creating a custom role.
type CreateCustomRoleRequest struct {
	Name         string                      `json:"name"`
	Description  string                      `json:"description"`
	BaseRoleType string                      `json:"base_role_type"`
	Permissions  []CustomRolePermissionEntry `json:"permissions"`
}

// UpdateCustomRolePermissionsRequest replaces permissions for a custom role.
type UpdateCustomRolePermissionsRequest struct {
	RoleID      string                      `json:"role_id"`
	Permissions []CustomRolePermissionEntry `json:"permissions"`
}

// CustomRoleResponse is the response for custom role operations.
type CustomRoleResponse struct {
	RoleID       string                      `json:"role_id"`
	Name         string                      `json:"name"`
	Description  string                      `json:"description"`
	BaseRoleType string                      `json:"base_role_type"`
	Permissions  []CustomRolePermissionEntry `json:"permissions"`
}
