package types

import "time"

type RoleAssignmentDirectoryRequest struct {
	Page      int      `json:"page"`
	Size      int      `json:"size"`
	Status    string   `json:"status"`
	Search    string   `json:"search"`
	RoleTypes []string `json:"role_types"`
}

type DirectoryRoleAssignment struct {
	ID           string     `json:"id,omitempty"`
	AuthUserID   string     `json:"auth_user_id,omitempty"`
	TenantID     string     `json:"tenant_id,omitempty"`
	CompanyID    *string    `json:"company_id,omitempty"`
	RoleID       string     `json:"role_id,omitempty"`
	RoleType     string     `json:"role_type,omitempty"`
	Status       string     `json:"status,omitempty"`
	IsActive     *bool      `json:"is_active,omitempty"`
	ApprovalNote string     `json:"approval_note,omitempty"`
	ValidFrom    *time.Time `json:"valid_from,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	// WarehouseIDs are the branches the role is limited to; none covers them all.
	WarehouseIDs []string `json:"warehouse_ids,omitempty"`
}

type RoleAssignmentDirectoryItem struct {
	Assignment    DirectoryRoleAssignment `json:"assignment"`
	AssignmentIDs []string                `json:"assignment_ids"`
	RecordCount   int                     `json:"record_count"`
	Effective     bool                    `json:"effective"`
	DisplayName   string                  `json:"display_name,omitempty"`
	Email         string                  `json:"email,omitempty"`
	RoleName      string                  `json:"role_name,omitempty"`
	CompanyName   string                  `json:"company_name,omitempty"`
}

type RoleAssignmentDirectoryResponse struct {
	Items         []RoleAssignmentDirectoryItem `json:"items"`
	Total         int64                         `json:"total"`
	SourceRecords int64                         `json:"source_records"`
	Active        int64                         `json:"active"`
	Pending       int64                         `json:"pending"`
	Matched       int64                         `json:"matched"`
	Page          int32                         `json:"page"`
	Size          int32                         `json:"size"`
}
