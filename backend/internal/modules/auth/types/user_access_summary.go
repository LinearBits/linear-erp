package types

type UserAccessSummaryRequest struct {
	UserIDs []string `json:"user_ids"`
}

type UserAccessRole struct {
	Type string `json:"type,omitempty"`
	Name string `json:"name,omitempty"`
	// Branches is how many branches the role is limited to; 0 covers them all.
	Branches int `json:"branches,omitempty"`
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
