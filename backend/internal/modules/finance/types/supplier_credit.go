package types

// SupplierCreditNoteRequest records a supplier's credit against one of their
// issued bills (createSupplierCreditNote): the bill lines it names, each by an
// amount before tax, or with no lines all that is left of the bill. The
// credit note keeps each line's tax rate and is booked where the line was.
type SupplierCreditNoteRequest struct {
	BillID string               `json:"bill_id"`
	Lines  []SupplierCreditLine `json:"lines,omitempty"`
	Reason string               `json:"reason"`
	// SupplierReference is the number on the supplier's own credit note.
	SupplierReference string `json:"supplier_reference,omitempty"`
	// Date (YYYY-MM-DD) is the credit note's date; blank is today.
	Date string `json:"date,omitempty"`
	// Draft keeps the note a draft to issue later; it is issued otherwise.
	Draft          bool   `json:"draft,omitempty"`
	IdempotencyKey string `json:"idempotency_key"`
}

// SupplierCreditLine credits one bill line, by its position in the bill's
// items (from 0). Amount is before tax and after the bill's own discount.
type SupplierCreditLine struct {
	Line   int     `json:"line"`
	Amount float64 `json:"amount"`
}

// SupplierCreditNoteResult is the credit note and where its credit went: off
// the bill, onto the supplier's other open bills, or left with the supplier.
type SupplierCreditNoteResult struct {
	CreditNoteID     string  `json:"credit_note_id"`
	CreditNoteNumber string  `json:"credit_note_number,omitempty"`
	BillID           string  `json:"bill_id"`
	BillNumber       string  `json:"bill_number"`
	Status           string  `json:"status"`
	Currency         string  `json:"currency"`
	Total            float64 `json:"total"`
	AppliedToBill    float64 `json:"applied_to_bill"`
	AppliedElsewhere float64 `json:"applied_elsewhere"`
	LeftWithSupplier float64 `json:"left_with_supplier"`
	BillBalance      float64 `json:"bill_balance"`
	AlreadyRecorded  bool    `json:"already_recorded,omitempty"`
}

// PreviewSupplierCreditNoteRequest reads what a bill has left to credit.
type PreviewSupplierCreditNoteRequest struct {
	BillID string `json:"bill_id"`
}

// SupplierCreditPreview is a bill and what is left to credit of each line.
type SupplierCreditPreview struct {
	BillID       string                `json:"bill_id"`
	BillNumber   string                `json:"bill_number"`
	BillDate     string                `json:"bill_date"`
	SupplierID   string                `json:"supplier_id"`
	SupplierName string                `json:"supplier_name"`
	Currency     string                `json:"currency"`
	Total        float64               `json:"total"`
	Balance      float64               `json:"balance_due"`
	Credited     float64               `json:"credited"`
	Lines        []SupplierCreditable  `json:"lines"`
	Drafts       []SupplierCreditDraft `json:"drafts"`
}

// SupplierCreditable is a bill line's amount and tax, and what is left to
// credit of the amount.
type SupplierCreditable struct {
	Line        int     `json:"line"`
	Description string  `json:"description"`
	BookedTo    string  `json:"booked_to,omitempty"`
	Amount      float64 `json:"amount"`
	Tax         float64 `json:"tax"`
	Left        float64 `json:"left"`
}

// SupplierCreditDraft is a credit note of the bill that is not issued yet, as
// a return to the supplier leaves one.
type SupplierCreditDraft struct {
	ID    string  `json:"id"`
	Total float64 `json:"total"`
}
