package plugincaps

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

const CapReturnsProcess = "returns.process"

// ReturnStatusCompleted is a return's only status: processReturn creates it
// with its refund, restock and journal, and it is final.
const ReturnStatusCompleted = "completed"

// ValidateReturnRequest is the neutral payload for return validation against a sale.
type ValidateReturnRequest struct {
	TenantID  string `json:"tenant_id"`
	CompanyID string `json:"company_id"`
	SaleID    string `json:"sale_id"`
	Reason    string `json:"reason"`
	// ApprovalToken is a return_window_override approval for this sale. It is
	// spent only when the configured window has expired; it then extends the
	// window to ReturnWindowDays, or waives it when ReturnWindowDays is 0.
	ReturnWindowDays int    `json:"return_window_days"`
	ApprovalToken    string `json:"approval_token"`
	// RestockingFeePercent can raise the policy fee; lowering it needs a
	// caller who may approve POS exceptions (supervisor/manager).
	RestockingFeePercent float64 `json:"restocking_fee_percent"`
	// RestockingFeeGiven marks RestockingFeePercent as decided by a person, so
	// 0 waives the policy fee and a caller who may not lower it is refused.
	RestockingFeeGiven bool             `json:"-"`
	Items              []ReturnItemItem `json:"items"`
	// SkipRefundAuthority leaves the role refund-limit check to the caller
	// (processReturn, which also accepts a manager's refund approval).
	SkipRefundAuthority bool `json:"-"`
	// AsOf is when an offline return was made (its terminal queued it): the
	// return window is measured to then instead of to now.
	AsOf *time.Time `json:"-"`
}

// ReturnItemItem is one line on a return validation request.
type ReturnItemItem struct {
	ProductID string  `json:"product_id"`
	VariantID string  `json:"variant_id"`
	Quantity  float64 `json:"quantity"`
	// SaleLineIndex is the position, in the sale's items, of the line the
	// units come back from. Unset, they are taken from the matching lines
	// that sold cheapest first.
	SaleLineIndex *int `json:"sale_line_index,omitempty"`
}

// ReturnSaleLineTake is how many units a return item took from one sale line
// (Index is the line's position in the sale's items). Stored on the return so
// later returns of the same sale see exactly which lines are spent.
type ReturnSaleLineTake struct {
	Index    int     `json:"index"`
	Quantity float64 `json:"quantity"`
}

// Machine-readable reasons a return is refused (ValidateReturnResponse.ReasonCode).
const (
	ReturnRefusalSaleNotReturnable = "sale_not_returnable"
	ReturnRefusalWindowExpired     = "return_window_expired"
	ReturnRefusalInvalidItems      = "return_invalid"
	ReturnRefusalPolicy            = "policy_rejected"
	ReturnRefusalNotPermitted      = "refund_not_permitted"
	ReturnRefusalLimitExceeded     = "refund_limit_exceeded"
)

// ValidateReturnResponse is the outcome of return validation.
type ValidateReturnResponse struct {
	Valid              bool                  `json:"valid"`
	Reason             string                `json:"reason,omitempty"`
	ReasonCode         string                `json:"reason_code,omitempty"`
	Issues             []string              `json:"issues,omitempty"`
	SaleID             string                `json:"sale_id"`
	Items              []ValidatedReturnItem `json:"items,omitempty"`
	TotalRefund        float64               `json:"total_refund"`
	TotalRestockingFee float64               `json:"total_restocking_fee"`
	NetRefund          float64               `json:"net_refund"`
	ReturnWindowDays   int                   `json:"return_window_days"`
	// Subtotal is the refunded value before tax, after discounts and the
	// restocking fee; TaxRefund the tax refunded. NetRefund = Subtotal + TaxRefund.
	Subtotal             float64 `json:"subtotal"`
	TaxRefund            float64 `json:"tax_refund"`
	RestockingFeePercent float64 `json:"restocking_fee_percent"`
	// WindowOverriddenBy is the approver whose return_window_override
	// approval admitted this return past the configured window.
	WindowOverriddenBy string `json:"window_overridden_by,omitempty"`
	// RefundNeedsApproval tells a till previewing the return that the caller may
	// not refund it alone. Offline, nothing else stops cash leaving the drawer.
	RefundNeedsApproval bool `json:"refund_needs_approval"`
}

// ValidatedReturnItem is a validated return line with refund breakdown.
// LineRefund is the value paid for the returned units before tax (discounts
// applied), Subtotal that value less the restocking fee, Tax the tax refunded
// and NetRefund = Subtotal + Tax.
type ValidatedReturnItem struct {
	// RequestIndex is the position of the request line this item prices.
	RequestIndex  int     `json:"request_index"`
	ProductID     string  `json:"product_id"`
	VariantID     string  `json:"variant_id,omitempty"`
	Quantity      float64 `json:"quantity"`
	UnitPrice     float64 `json:"unit_price"`
	LineRefund    float64 `json:"line_refund"`
	RestockingFee float64 `json:"restocking_fee"`
	Subtotal      float64 `json:"subtotal"`
	Tax           float64 `json:"tax"`
	NetRefund     float64 `json:"net_refund"`
	// SaleLines are the sale lines the units were taken from.
	SaleLines []ReturnSaleLineTake `json:"sale_lines,omitempty"`
}

// ReturnsProcessPort validates POS/sales returns without importing the returns module.
type ReturnsProcessPort interface {
	ValidateReturn(ctx context.Context, req ValidateReturnRequest) (*ValidateReturnResponse, error)
}

// DecodeReturnSaleLines reads the sale_lines a stored return item recorded.
// ok is false for an item stored before returns recorded their lines.
func DecodeReturnSaleLines(item map[string]any) (takes []ReturnSaleLineTake, ok bool, err error) {
	raw, present := item["sale_lines"]
	if !present || raw == nil {
		return nil, false, nil
	}
	encoded, err := json.Marshal(raw)
	if err == nil {
		err = json.Unmarshal(encoded, &takes)
	}
	if err != nil || len(takes) == 0 {
		return nil, false, errors.New("return item has invalid sale_lines")
	}
	return takes, true, nil
}
