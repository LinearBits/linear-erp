package erp

import "github.com/LinearBits/linear-bits/shared/erpcontract"

// Bridge DTOs and sentinel errors are canonical in shared/erpcontract so
// host packages can depend on the contract without importing backend/erp
// implementation code. Type aliases preserve full source compatibility inside package erp.
type (
	ClientError               = erpcontract.ClientError
	CompanySummary            = erpcontract.CompanySummary
	WorkspaceSummary          = erpcontract.WorkspaceSummary
	TenantOverview            = erpcontract.TenantOverview
	ProvisionWorkspaceRequest = erpcontract.ProvisionWorkspaceRequest
	ProvisionWorkspaceResult  = erpcontract.ProvisionWorkspaceResult
	WorkspaceCreationQuota    = erpcontract.WorkspaceCreationQuota
	WorkspaceHostInfo         = erpcontract.WorkspaceHostInfo
)

var (
	// ErrWorkspaceAccessDenied indicates the Pad user has no active membership in
	// the requested ERP tenant or is not permitted to launch it.
	ErrWorkspaceAccessDenied = erpcontract.ErrWorkspaceAccessDenied
)
