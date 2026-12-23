package types

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenantsettings"
)

// Workspace governance policies (tenant-scoped).

type WorkspacePoliciesResponse struct {
	MfaEnforcement string `json:"mfa_enforcement"`
	// AuditRetentionDays is how long this workspace's audit log is kept: the
	// period it chose, or the standard one (AuditRetentionIsStandard).
	AuditRetentionDays         int  `json:"audit_retention_days"`
	AuditRetentionIsStandard   bool `json:"audit_retention_is_standard"`
	AuditRetentionStandardDays int  `json:"audit_retention_standard_days"`
	AuditRetentionMinDays      int  `json:"audit_retention_min_days"`
}

type UpdateWorkspacePoliciesRequest struct {
	MfaEnforcement *string `json:"mfa_enforcement,omitempty"`
	// AuditRetentionDays is the new period, or 0 to go back to the standard one.
	AuditRetentionDays *int `json:"audit_retention_days,omitempty"`
}

type DeleteTenantWorkspaceRequest struct {
	ConfirmationName string `json:"confirmation_name"`
}

type DeleteTenantWorkspaceResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	// RestoreUntil is when the owner can no longer bring the workspace back.
	RestoreUntil time.Time `json:"restore_until"`
}

type TenantSsoConfigResponse = tenantsettings.TenantSsoConfigResponse

type UpdateTenantSsoConfigRequest = tenantsettings.UpdateTenantSsoConfigRequest
