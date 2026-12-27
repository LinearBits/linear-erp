package types

import "time"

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
	CustomRoleRules
}

// UpdateCustomRolePermissionsRequest replaces permissions for a custom role.
// A rule left out keeps what is stored; an empty one removes it.
type UpdateCustomRolePermissionsRequest struct {
	RoleID string `json:"role_id"`
	// UpdatedAt is the updated_at of the copy that was edited: a role saved
	// since then is refused. Left out, nothing is compared.
	UpdatedAt   *time.Time                  `json:"updated_at,omitempty"`
	Permissions []CustomRolePermissionEntry `json:"permissions"`
	CustomRoleRules
}

// CustomRoleRules are the rules a custom role has beside its permissions.
type CustomRoleRules struct {
	// DataScope is whose records the role reaches.
	DataScope *RoleDataScope `json:"data_scope,omitempty"`
	// FieldRules are the fields the role does not see, or sees and may not
	// change.
	FieldRules *[]RoleFieldRule `json:"field_rules,omitempty"`
	// Restrictions are what the role never allows, whatever it is granted.
	Restrictions *[]RoleRestriction `json:"restrictions,omitempty"`
}

// RoleDataScope is "company" (all of the company's records), "locations" (the
// branches chosen for each person who holds the role) or "own" (the records
// they made themselves). Records are the further record types an "own" role is
// held to.
type RoleDataScope struct {
	Type    string   `json:"type"`
	Records []string `json:"records,omitempty"`
}

// RoleFieldRule keeps one field of a record type from a role: access is
// "hidden" or "read_only".
type RoleFieldRule struct {
	Resource string `json:"resource"`
	Field    string `json:"field"`
	Access   string `json:"access"`
}

// RoleRestriction is one action a role never allows; resource "*" is every
// record type.
type RoleRestriction struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
}

// BuiltInRole is one role every company can give, with what it allows by
// record type.
type BuiltInRole struct {
	RoleType    string              `json:"role_type"`
	Permissions map[string][]string `json:"permissions"`
}

// CustomRoleResponse is the response for custom role operations.
type CustomRoleResponse struct {
	RoleID       string                      `json:"role_id"`
	Name         string                      `json:"name"`
	Description  string                      `json:"description"`
	BaseRoleType string                      `json:"base_role_type"`
	Permissions  []CustomRolePermissionEntry `json:"permissions"`
	// BasePermissions is what the built-in role under this one allows, by
	// record type: it counts wherever Permissions says nothing.
	BasePermissions map[string][]string `json:"base_permissions,omitempty"`
	// UpdatedAt goes back with updateCustomRolePermissions.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	CustomRoleRules
}
