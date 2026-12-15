package types

import "github.com/LinearBits/linear-erp/internal/platform/tenantsettings"

// Workspace governance policies (tenant-scoped).

type WorkspacePoliciesResponse struct {
	MfaEnforcement string `json:"mfa_enforcement"`
}

type UpdateWorkspacePoliciesRequest struct {
	MfaEnforcement *string `json:"mfa_enforcement,omitempty"`
}

type DeleteTenantWorkspaceRequest struct {
	ConfirmationName string `json:"confirmation_name"`
}

type DeleteTenantWorkspaceResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
}

type TenantSsoConfigResponse = tenantsettings.TenantSsoConfigResponse

type UpdateTenantSsoConfigRequest = tenantsettings.UpdateTenantSsoConfigRequest
