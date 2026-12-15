package types

type ProvisionTenantResponse struct {
	Success   bool   `json:"success"`
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	// Host is the workspace subdomain label.
	Host   string `json:"host"`
	Status string `json:"status"`
}

type ApprovalRouteResult struct {
	AutoApprove           bool
	PrimaryApproverRole   string
	SecondaryApproverRole string
	ApproverChain         []string
	UsedLogic             bool
	ProcessRunID          string
}
