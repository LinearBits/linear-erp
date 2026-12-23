package types

import "github.com/LinearBits/linear-erp/internal/platform/plugincaps"

// OrderDepositsRequest names the sales order or the quotation, one of them.
type OrderDepositsRequest struct {
	SalesOrderID string `json:"sales_order_id,omitempty"`
	QuotationID  string `json:"quotation_id,omitempty"`
}

// OrderDeposits is what a sales order or a quotation asks for and holds ahead
// of its invoices, in the company's currency.
type OrderDeposits struct {
	SalesOrderID string `json:"sales_order_id,omitempty"`
	QuotationID  string `json:"quotation_id,omitempty"`
	Number       string `json:"number"`
	Status       string `json:"status"`
	CustomerID   string `json:"customer_id"`
	CustomerName string `json:"customer_name"`
	Currency     string `json:"currency"`
	// Total is the document's. Paid is what its issued invoices have settled,
	// by deposits or any other way; Held what its deposits still hold.
	Total    float64 `json:"total"`
	Invoiced float64 `json:"invoiced"`
	Paid     float64 `json:"paid"`
	Held     float64 `json:"held"`
	// AwaitingRefund is the part of Held a refund waiting for approval would
	// pay back.
	AwaitingRefund float64 `json:"awaiting_refund"`
	LeftToPay      float64 `json:"left_to_pay"`
	// Asked is the deposit the document asks for (AskedPercent when it asks for
	// a share), and AskedLeft what of it is still to come.
	Asked        float64 `json:"asked"`
	AskedPercent float64 `json:"asked_percent,omitempty"`
	AskedLeft    float64 `json:"asked_left"`
	// CanTake is false when no deposit can be taken now; TakeRefusal says why.
	CanTake     bool                 `json:"can_take"`
	TakeRefusal string               `json:"take_refusal,omitempty"`
	Deposits    []plugincaps.Deposit `json:"deposits"`
	// Layaway is what was agreed when the goods were set aside at a till, nil
	// for an ordinary order.
	Layaway *Layaway `json:"layaway,omitempty"`
}

// TakeOrderDepositRequest takes money for a sales order or an accepted
// quotation. RegisterID and SessionID are the till that takes it.
type TakeOrderDepositRequest struct {
	SalesOrderID     string  `json:"sales_order_id,omitempty"`
	QuotationID      string  `json:"quotation_id,omitempty"`
	Amount           float64 `json:"amount"`
	PaymentMethod    string  `json:"payment_method"`
	PaymentAccountID string  `json:"payment_account_id,omitempty"`
	RegisterID       string  `json:"register_id,omitempty"`
	SessionID        string  `json:"session_id,omitempty"`
	PaidOn           string  `json:"paid_on,omitempty"`
	Reference        string  `json:"reference,omitempty"`
	Notes            string  `json:"notes,omitempty"`
	IdempotencyKey   string  `json:"idempotency_key"`
}

// TakeOrderDepositResponse is the deposit taken and where the document stands.
type TakeOrderDepositResponse struct {
	Deposit plugincaps.Deposit `json:"deposit"`
	Order   OrderDeposits      `json:"order"`
}

// RefundOrderDepositRequest pays held money back: at a till (RegisterID and
// SessionID), or from a cash or bank account. Amount 0 is all that is held.
type RefundOrderDepositRequest struct {
	SalesOrderID     string  `json:"sales_order_id,omitempty"`
	QuotationID      string  `json:"quotation_id,omitempty"`
	DepositID        string  `json:"deposit_id,omitempty"`
	Amount           float64 `json:"amount,omitempty"`
	PaymentMethod    string  `json:"payment_method,omitempty"`
	PaymentAccountID string  `json:"payment_account_id,omitempty"`
	RegisterID       string  `json:"register_id,omitempty"`
	SessionID        string  `json:"session_id,omitempty"`
	Date             string  `json:"date,omitempty"`
	Reference        string  `json:"reference,omitempty"`
	Reason           string  `json:"reason,omitempty"`
	// ApprovalToken is a manager's approval of a till refund the caller may
	// not make alone (action refund_deposit, bound to the document and amount).
	ApprovalToken  string `json:"approval_token,omitempty"`
	IdempotencyKey string `json:"idempotency_key"`
}

// KeepOrderDepositRequest makes held money the company's own.
type KeepOrderDepositRequest struct {
	SalesOrderID string  `json:"sales_order_id,omitempty"`
	QuotationID  string  `json:"quotation_id,omitempty"`
	DepositID    string  `json:"deposit_id,omitempty"`
	Amount       float64 `json:"amount,omitempty"`
	// AccountID is the income account it goes to.
	AccountID      string `json:"account_id"`
	Reason         string `json:"reason"`
	Date           string `json:"date,omitempty"`
	IdempotencyKey string `json:"idempotency_key"`
}

// ReleaseOrderDepositResponse is what a refund or a keep did.
type ReleaseOrderDepositResponse struct {
	Release plugincaps.DepositRelease `json:"release"`
	Order   OrderDeposits             `json:"order"`
}

// ReturnKeptDepositRequest holds a kept part of a deposit for its document
// again. UseID is the keep (OrderDeposits.deposits[].uses[].id).
type ReturnKeptDepositRequest struct {
	SalesOrderID string `json:"sales_order_id,omitempty"`
	QuotationID  string `json:"quotation_id,omitempty"`
	UseID        string `json:"use_id"`
	Reason       string `json:"reason,omitempty"`
}
