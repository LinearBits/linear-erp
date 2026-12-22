package types

// What a default cost center is set for.
const (
	CostSourceWarehouse = "warehouse"
	CostSourceRegister  = "register"
)

// CostCenter is a branch, a department or a project (Kind) income and costs
// are split by. An inactive one takes no new postings.
type CostCenter struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	ParentID string `json:"parent_id,omitempty"`
	Active   bool   `json:"active"`
}

// Label is how the cost center reads in a message: its name, else its code.
func (c CostCenter) Label() string {
	if c.Name != "" {
		return c.Name
	}
	return c.Code
}

// CostCenterDefault books a warehouse's or a till's postings to a cost center.
type CostCenterDefault struct {
	SourceType   string `json:"source_type"`
	SourceID     string `json:"source_id"`
	CostCenterID string `json:"cost_center_id"`
}

// CostCenterLedgerRow is one account's totals in one cost center ("" is
// unassigned).
type CostCenterLedgerRow struct {
	CostCenterID   string
	AccountID      string
	AccountCode    string
	AccountName    string
	AccountType    string
	AccountSubtype string
	Debit          float64
	Credit         float64
}

// CostCenterDefaults is what is booked to each cost center by default.
type CostCenterDefaults struct {
	Defaults []CostCenterDefault `json:"defaults"`
}
