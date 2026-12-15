package types

import (
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/platform/store"
)

type Role struct {
	store.BaseModel
	RoleName          string          `json:"role_name"          db:"role_name"`
	RoleCode          string          `json:"role_code"          db:"role_code"`
	BaseRoleType      string          `json:"base_role_type"     db:"base_role_type"`
	DataScope         string          `json:"data_scope"         db:"data_scope"`
	Color             string          `json:"color"              db:"color"`
	Description       string          `json:"description"        db:"description"`
	Priority          int32           `json:"priority"           db:"priority"`
	IsActive          bool            `json:"is_active"          db:"is_active"`
	IsSystemRole      bool            `json:"is_system_role"     db:"is_system_role"`
	Metadata          json.RawMessage `json:"metadata"           db:"metadata"`
	Restrictions      json.RawMessage `json:"restrictions"       db:"restrictions"`
	FieldPermissions  json.RawMessage `json:"field_permissions"  db:"field_permissions"`
	Permissions       json.RawMessage `json:"permissions"        db:"permissions"`
	PageAccess        []string        `json:"page_access"        db:"page_access"`
	ModuleAccess      []string        `json:"module_access"      db:"module_access"`
	IncompatibleRoles []string        `json:"incompatible_roles" db:"incompatible_roles"`
	ParentRoleID      string          `json:"parent_role_id"     db:"parent_role_id"`
	TemplateID        string          `json:"template_id"        db:"template_id"`
}

type UserRole struct {
	store.BaseModel
	UserID       string          `json:"user_id"       db:"user_id"`
	AuthUserID   string          `json:"auth_user_id"  db:"auth_user_id"`
	RoleID       string          `json:"role_id"       db:"role_id"`
	RoleType     string          `json:"role_type"     db:"role_type"`
	AssignedBy   string          `json:"assigned_by"   db:"assigned_by"`
	ApprovalNote string          `json:"approval_note" db:"approval_note"`
	Status       string          `json:"status"        db:"status"`
	IsActive     bool            `json:"is_active"     db:"is_active"`
	IsDefault    bool            `json:"is_default"    db:"is_default"`
	Permissions  json.RawMessage `json:"permissions"   db:"permissions"`
}
