package types

// ReimburseExpenseRequest pays out one approved Expense (reimburseExpense):
// Dr the payable its approval accrued / Cr the cash or bank account paid from.
type ReimburseExpenseRequest struct {
	ExpenseID string `json:"expense_id"`
	// PaymentAccountID is the cash/bank account paid from (account id or
	// code); blank is the company's bank account.
	PaymentAccountID string `json:"payment_account_id,omitempty"`
	// PaymentDate (YYYY-MM-DD) dates the payment; blank is today.
	PaymentDate string `json:"payment_date,omitempty"`
}

// ExpenseSupplier is who an expense was bought from (a supplier on file, or a
// name) and the tax its receipt shows, which is part of the amount and is
// claimed as input tax.
type ExpenseSupplier struct {
	SupplierID   string  `json:"supplier_id,omitempty"`
	SupplierName string  `json:"supplier_name,omitempty"`
	TaxAmount    float64 `json:"tax_amount,omitempty"`
}

// RecordPettyCashExpenseRequest books an expense paid in cash from an open
// POS drawer (recordPettyCashExpense).
type RecordPettyCashExpenseRequest struct {
	SessionID       string  `json:"session_id"`
	Amount          float64 `json:"amount"`
	Category        string  `json:"category,omitempty"`
	Description     string  `json:"description"`
	ReferenceNumber string  `json:"reference_number,omitempty"`
	// HasReceipt says that a receipt is at hand and is attached to the expense
	// once it is recorded. A reference number counts as a receipt too.
	HasReceipt bool   `json:"has_receipt,omitempty"`
	Notes      string `json:"notes,omitempty"`
	ExpenseSupplier
	// IdempotencyKey identifies the recording: a retry returns the first one.
	IdempotencyKey string `json:"idempotency_key"`
	// ApprovalToken is a manager's approval (action petty_cash, resource the
	// session, amount the payout), needed when the caller may not approve
	// expenses.
	ApprovalToken string `json:"approval_token,omitempty"`
}

// RecordPaidExpenseRequest books an expense the owner has already paid, in one
// step and without an approval round (recordPaidExpense): the shop's
// "record an expense" form.
type RecordPaidExpenseRequest struct {
	Amount      float64 `json:"amount"`
	Category    string  `json:"category,omitempty"`
	Description string  `json:"description"`
	// ExpenseDate (YYYY-MM-DD) dates the expense and its journal; blank is today.
	ExpenseDate string `json:"expense_date,omitempty"`
	// PaymentMethod is cash (paid from cash on hand) or card / bank_transfer
	// (paid from the bank); blank is cash.
	PaymentMethod string `json:"payment_method,omitempty"`
	// PaymentAccountID is a cash/bank account (id or code) to pay from instead
	// of the one the payment method picks.
	PaymentAccountID string `json:"payment_account_id,omitempty"`
	ReferenceNumber  string `json:"reference_number,omitempty"`
	// ReceiptURLs are uploaded receipt files (images or PDFs) kept on the expense.
	ReceiptURLs []string `json:"receipt_urls,omitempty"`
	// HasReceipt says that a receipt is at hand and is attached to the expense
	// once it is recorded. A receipt file or a reference number counts as a
	// receipt too.
	HasReceipt bool   `json:"has_receipt,omitempty"`
	Notes      string `json:"notes,omitempty"`
	// CostCenterID is the branch, department or project the money was spent for.
	CostCenterID string `json:"cost_center_id,omitempty"`
	ExpenseSupplier
	// IdempotencyKey identifies the recording: a retry returns the first one.
	IdempotencyKey string `json:"idempotency_key"`
}
