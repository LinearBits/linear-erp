package types

// TaxReportRequest names a tax return (submitTaxReport, approveTaxReport).
type TaxReportRequest struct {
	ID string `json:"id"`
}

// ReopenTaxReportRequest takes a filed return back to a draft
// (reopenTaxReport), to correct and file it again.
type ReopenTaxReportRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

// PayTaxReturnRequest records money paid to the tax authority for a filed
// return, or refunded by it when the return's input tax is the larger
// (payTaxReturn).
type PayTaxReturnRequest struct {
	ID     string  `json:"id"`
	Amount float64 `json:"amount"`
	// PaymentDate is YYYY-MM-DD; today when empty.
	PaymentDate string `json:"payment_date"`
	// PaymentAccountID is the cash or bank account (id or code) paid from, or
	// a refund is paid into.
	PaymentAccountID string `json:"payment_account_id"`
	// Reference is the tax authority's or the bank's payment reference.
	Reference string `json:"reference"`
	// IdempotencyKey identifies the recording: a retry answers with the first
	// one.
	IdempotencyKey string `json:"idempotency_key"`
}

// ReverseTaxPaymentRequest takes a recorded tax payment back
// (reverseTaxPayment).
type ReverseTaxPaymentRequest struct {
	PaymentID string `json:"payment_id"`
	Reason    string `json:"reason"`
}

// TaxPaymentResult answers payTaxReturn and reverseTaxPayment.
type TaxPaymentResult struct {
	PaymentID string `json:"payment_id"`
	ID        string `json:"id"`
	// Direction is payment (to the tax authority) or refund (from it).
	Direction string  `json:"direction"`
	Amount    float64 `json:"amount"`
	JournalID string  `json:"journal_id"`
	// Outstanding is what is left to pay, or to be refunded, on the return.
	Outstanding     float64 `json:"outstanding"`
	AlreadyRecorded bool    `json:"already_recorded,omitempty"`
}
