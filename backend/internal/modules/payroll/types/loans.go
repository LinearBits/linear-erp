package types

// EntityEmployeeLoan is a salary advance or staff loan (employee_loans).
// EntityEmployeeLoanEntry is one movement of what is owed on it
// (employee_loan_entries).
const (
	EntityEmployeeLoan      = "EmployeeLoan"
	EntityEmployeeLoanEntry = "EmployeeLoanEntry"
)

// Loan kinds (employee_loans.kind).
const (
	LoanKindAdvance = "advance"
	LoanKindLoan    = "loan"
)

// Loan statuses (employee_loans.status). A loan is active while something is
// owed on it.
const (
	LoanRequested  = "requested"
	LoanApproved   = "approved"
	LoanActive     = "active"
	LoanSettled    = "settled"
	LoanWrittenOff = "written_off"
	LoanRejected   = "rejected"
	LoanCancelled  = "cancelled"
)

// Loan movements (employee_loan_entries.entry_type).
const (
	LoanEntryPaidOut   = "paid_out"
	LoanEntryPayroll   = "payroll"
	LoanEntryRepayment = "repayment"
	LoanEntryWriteOff  = "write_off"
	LoanEntryReversal  = "reversal"
)

// PayItemSourceLoan is an instalment of a staff loan; the source id is the
// loan. Only the loan's own functions change it.
const PayItemSourceLoan = "employee_loan"

// LoanRequest names a loan; Reason says why (rejecting, cancelling and
// writing off need one).
type LoanRequest struct {
	ID     string `json:"id"`
	Reason string `json:"reason,omitempty"`
}

// LoanResult reports a loan after a step.
type LoanResult struct {
	ID             string  `json:"id"`
	Status         string  `json:"status"`
	Outstanding    float64 `json:"outstanding"`
	JournalEntryID string  `json:"journal_entry_id,omitempty"`
	// AlreadyDone: the step was recorded before; nothing changed.
	AlreadyDone bool `json:"already_done,omitempty"`
}

// PayOutLoanRequest hands an approved loan over.
type PayOutLoanRequest struct {
	ID string `json:"id"`
	// PaymentAccountID is the bank or cash account paid from; blank is the
	// company's payroll bank account.
	PaymentAccountID string `json:"payment_account_id,omitempty"`
	// PaymentMethod is bank, cash or other; blank is bank.
	PaymentMethod string `json:"payment_method,omitempty"`
	PaymentDate   string `json:"payment_date,omitempty"`
	Reference     string `json:"reference,omitempty"`
}

// LoanRepaymentRequest records money an employee paid back outside payroll.
// RepaymentID (a UUID the caller chooses) makes a retry safe.
type LoanRepaymentRequest struct {
	ID               string  `json:"id"`
	RepaymentID      string  `json:"repayment_id"`
	Amount           float64 `json:"amount"`
	PaymentAccountID string  `json:"payment_account_id,omitempty"`
	PaymentMethod    string  `json:"payment_method,omitempty"`
	PaymentDate      string  `json:"payment_date,omitempty"`
	Reference        string  `json:"reference,omitempty"`
}

// ReverseLoanEntryRequest undoes a repayment or a write-off.
type ReverseLoanEntryRequest struct {
	EntryID string `json:"entry_id"`
	Reason  string `json:"reason"`
}

// RescheduleLoanRequest changes the instalments payroll has not taken yet.
type RescheduleLoanRequest struct {
	ID                string  `json:"id"`
	InstallmentAmount float64 `json:"installment_amount"`
	NextDeductionDate string  `json:"next_deduction_date"`
}

// RequestLoanRequest is an employee asking for an advance or a loan of their
// own. RequestID (a UUID the caller chooses) makes a retry safe.
type RequestLoanRequest struct {
	RequestID          string  `json:"request_id"`
	Kind               string  `json:"kind,omitempty"`
	Principal          float64 `json:"principal"`
	InstallmentAmount  float64 `json:"installment_amount,omitempty"`
	FirstDeductionDate string  `json:"first_deduction_date"`
	Reason             string  `json:"reason,omitempty"`
}

// MyLoansRequest asks for the caller's own loans.
type MyLoansRequest struct{}

// MyLoan is a loan as its employee sees it.
type MyLoan struct {
	ID                 string  `json:"id"`
	Kind               string  `json:"kind"`
	Status             string  `json:"status"`
	Principal          float64 `json:"principal"`
	Outstanding        float64 `json:"outstanding"`
	InstallmentAmount  float64 `json:"installment_amount"`
	FirstDeductionDate string  `json:"first_deduction_date"`
	// The next instalment payroll takes; blank when none is waiting.
	NextDeductionDate   string  `json:"next_deduction_date,omitempty"`
	NextDeductionAmount float64 `json:"next_deduction_amount,omitempty"`
	Reason              string  `json:"reason,omitempty"`
	DecisionNote        string  `json:"decision_note,omitempty"`
	CreatedAt           string  `json:"created_at"`
}

// MyLoansResponse lists the caller's loans, newest first.
type MyLoansResponse struct {
	// CanRequest: the company lets staff ask for one here.
	CanRequest bool     `json:"can_request"`
	Currency   string   `json:"currency"`
	Loans      []MyLoan `json:"loans"`
}
