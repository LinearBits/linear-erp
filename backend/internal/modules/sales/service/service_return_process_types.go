package service

import (
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
)

// ProcessReturnItem is one returned line.
type ProcessReturnItem struct {
	ProductID   string  `json:"product_id"`
	VariantID   string  `json:"variant_id"`
	ProductName string  `json:"product_name"`
	Quantity    float64 `json:"quantity"`
	Reason      string  `json:"reason"`
	ReasonNotes string  `json:"reason_notes"`
	Condition   string  `json:"condition"`
	// Restock false keeps the units out of sellable stock (damaged, scrap);
	// unset restocks them. Units returned damaged or defective are never
	// restocked, whatever the flag says (restock()).
	Restock *bool `json:"restock"`
	// SerialNumbers / Batches identify the returned units of a serial- or
	// batch-tracked product; they must be ones the sale sold.
	SerialNumbers []string              `json:"serial_numbers"`
	Batches       []types.SaleBatchPick `json:"batches"`
	// SaleLineIndex names the sale line (its position in the sale's items)
	// the units come back from; unset, the cheapest matching lines are used.
	SaleLineIndex *int `json:"sale_line_index,omitempty"`
	// IntoStock puts the units in stock whatever their condition: a return
	// request scraps or sends back what cannot be sold by an adjustment of its
	// own. No client sets it.
	IntoStock bool `json:"-"`
}

func (it ProcessReturnItem) variant() string { return strings.TrimSpace(it.VariantID) }

func (it ProcessReturnItem) quantity() float64 { return it.Quantity }

// restock reports whether the returned units go back into sellable stock.
// Damaged and defective units never do: the till offers the choice per line,
// and a line marked damaged with the restock choice left on put broken goods
// back on the shelf count.
func (it ProcessReturnItem) restock() bool {
	if it.IntoStock {
		return true
	}
	if returnConditionUnsellable(it.Condition) {
		return false
	}
	return it.Restock == nil || *it.Restock
}

// returnConditionUnsellable names the conditions the till offers for goods
// that cannot be sold again.
func returnConditionUnsellable(condition string) bool {
	switch strings.ToLower(strings.TrimSpace(condition)) {
	case "damaged", "defective":
		return true
	}
	return false
}

// ProcessReturnRequest is a POS return of lines of one sale.
type ProcessReturnRequest struct {
	SaleID         string              `json:"sale_id"`
	IdempotencyKey string              `json:"idempotency_key"`
	Items          []ProcessReturnItem `json:"items"`
	// RefundMethod: original_payment (default), cash, card or store_credit.
	RefundMethod string `json:"refund_method"`
	// ExchangeCredit is, for an exchange, the value of the replacement goods:
	// up to that much of the refund is held as exchange credit for the
	// exchange sale to spend, and the rest is refunded through RefundMethod.
	ExchangeCredit float64 `json:"exchange_credit"`
	Reason         string  `json:"reason"`
	Notes          string  `json:"notes"`
	// RegisterID/SessionID are the register session paying the refund out.
	RegisterID           string  `json:"register_id"`
	SessionID            string  `json:"session_id"`
	RestockingFeePercent float64 `json:"restocking_fee_percent"`
	// RestockingFeeGiven marks the fee as decided by a person: see
	// plugincaps.ValidateReturnRequest.
	RestockingFeeGiven bool `json:"-"`
	ReturnWindowDays   int  `json:"return_window_days"`
	// ApprovalToken (action process_return, resource sale, amount net refund)
	// lets a caller without refund authority process this return.
	ApprovalToken string `json:"approval_token"`
	// WindowOverrideToken (action return_window_override, resource sale)
	// admits the return after the return window.
	WindowOverrideToken string `json:"window_override_token"`
	// CashRefundApprovalToken (action cash_refund, resource sale, amount the
	// non-cash part) lets the refund pay out in cash what the sale took by
	// card or another non-cash tender.
	CashRefundApprovalToken string `json:"cash_refund_approval_token"`
	// CardRefundConfirmed says the cashier already gave the card/online part
	// of the refund back on the card terminal (or gateway); it is then
	// recorded as refunded (manual) instead of pending. CardRefundReference
	// is the optional terminal receipt or gateway refund id.
	CardRefundConfirmed bool   `json:"card_refund_confirmed"`
	CardRefundReference string `json:"card_refund_reference"`
	CorrelationID       string `json:"correlation_id"`
	// QueuedAt is set by an offline terminal replaying a queued return: its
	// return window is measured to then, and a session force-closed since
	// takes it as a late return.
	QueuedAt *time.Time `json:"queued_at,omitempty"`
	// AskedAt is when the customer asked for the return on a return request:
	// its return window is measured to then, not to the day the goods arrived.
	AskedAt *time.Time `json:"-"`
}

func (r *ProcessReturnRequest) normalize() {
	r.SaleID = strings.TrimSpace(r.SaleID)
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	r.RefundMethod = strings.ToLower(strings.TrimSpace(r.RefundMethod))
	if r.RefundMethod == "" {
		r.RefundMethod = refundOriginalPayment
	}
	r.CardRefundReference = strings.TrimSpace(r.CardRefundReference)
	r.RegisterID = strings.TrimSpace(r.RegisterID)
	r.SessionID = strings.TrimSpace(r.SessionID)
}

// ProcessReturnRefund is one tender a return paid back through.
type ProcessReturnRefund struct {
	Method       string  `json:"method"`
	Amount       float64 `json:"amount"`
	Status       string  `json:"status"`
	PaymentID    string  `json:"payment_id,omitempty"`
	RefundStatus string  `json:"refund_status,omitempty"`
}

// ProcessReturnResponse is the committed return.
type ProcessReturnResponse struct {
	Success       bool           `json:"success"`
	Idempotent    bool           `json:"idempotent"`
	ReturnID      string         `json:"return_id"`
	ReturnNumber  string         `json:"return_number"`
	Return        map[string]any `json:"return"`
	NetRefund     float64        `json:"net_refund"`
	TaxRefund     float64        `json:"tax_refund"`
	RestockingFee float64        `json:"restocking_fee"`
	// RestockingFeePercent is the fee the return was made at.
	RestockingFeePercent float64               `json:"-"`
	Refunds              []ProcessReturnRefund `json:"refunds"`
	Sale                 map[string]any        `json:"sale,omitempty"`
	JournalStatus        string                `json:"journal_status,omitempty"`
	// LateReturn marks an offline return booked on its session after a
	// manager force-closed it.
	LateReturn bool `json:"late_return,omitempty"`
}
