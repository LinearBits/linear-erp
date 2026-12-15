package types

type UserAccessSummaryRequest struct {
	UserIDs []string `json:"user_ids"`
}

type UserAccessRole struct {
	Type string `json:"type,omitempty"`
	Name string `json:"name,omitempty"`
}

type UserAccessSummary struct {
	UserID       string           `json:"user_id"`
	Roles        []UserAccessRole `json:"roles"`
	CompanyCount *int             `json:"company_count,omitempty"`
	TenantWide   *bool            `json:"tenant_wide,omitempty"`
}

type UserAccessSummaryResponse struct {
	Items []UserAccessSummary `json:"items"`
}
