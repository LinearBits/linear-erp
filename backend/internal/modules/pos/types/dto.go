package types

// GetPosInitRequest contains parameters for initializing the POS terminal.
type GetPosInitRequest struct {
	Mode       string `json:"mode"`
	RegisterID string `json:"register_id"`
	Page       int    `json:"page"`
	Size       int    `json:"size"`
	TenantID   string `json:"tenant_id"`
	CompanyID  string `json:"company_id"`
	// Server-side search/filter for paginated product loading.
	Search     string `json:"search"`
	CategoryID string `json:"category_id"`
	BrandID    string `json:"brand_id"`
}

// ResolveRegisterRequest contains parameters for resolving a register's home scope.
type ResolveRegisterRequest struct {
	RegisterID string `json:"register_id"`
	TenantID   string `json:"tenant_id"`
	CompanyID  string `json:"company_id"`
}

// GetPosUsersRequest provides filter and pagination for POS-eligible users.
type GetPosUsersRequest struct {
	Page      int    `json:"page"`
	Size      int    `json:"size"`
	CompanyID string `json:"company_id"`
	TenantID  string `json:"tenant_id"`
}

// OpenSessionRequest opens a cashier session on a register. The descriptive
// session_data fields are the only client-supplied session columns; totals,
// status and identity are server-owned.
type OpenSessionRequest struct {
	RegisterID     string  `json:"register_id"`
	CashierID      string  `json:"cashier_id"`
	OpeningBalance float64 `json:"opening_balance"`
	// ApprovalToken is a server-minted manager approval, required when the
	// pos.session.open policy demands a manager.
	ApprovalToken string             `json:"approval_token"`
	SessionData   OpenSessionDetails `json:"session_data"`
}

// OpenSessionDetails are the descriptive columns a terminal records on open.
// The session number and the register and cashier names are the server's.
type OpenSessionDetails struct {
	DeviceID              string         `json:"device_id"`
	Notes                 string         `json:"notes"`
	DenominationBreakdown map[string]any `json:"denomination_breakdown"`
}

// GetSessionsRequest provides filter and pagination for session listing.
type GetSessionsRequest struct {
	Status     string `json:"status"`
	Page       int    `json:"page"`
	Size       int    `json:"size"`
	CompanyID  string `json:"company_id"`
	TenantID   string `json:"tenant_id"`
	RegisterID string `json:"register_id"`
	CashierID  string `json:"cashier_id"`
}

// GetProductVariantsRequest fetches variants for a specific product on-demand.
type GetProductVariantsRequest struct {
	ProductID string `json:"product_id"`
	// RegisterID picks the warehouse whose stock the variants carry.
	RegisterID string `json:"register_id"`
	TenantID   string `json:"tenant_id"`
	CompanyID  string `json:"company_id"`
}

// RecordPosProductClickRequest holds POS product view tracking payload.
type RecordPosProductClickRequest struct {
	ProductID string `json:"product_id"`
	CompanyID string `json:"company_id"`
	TenantID  string `json:"tenant_id"`
}
