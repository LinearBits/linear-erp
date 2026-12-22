package types

// EntityPayrollPayment is a payout of a run's net pay (all of its payslips, or
// some), or one that came back (payroll_payments).
const EntityPayrollPayment = "PayrollPayment"

// Kinds of payroll_payments rows.
const (
	PaymentKindPayment = "payment"
	PaymentKindReturn  = "return"
)

// How employees were paid (payroll_payments.method).
const (
	PaymentMethodBank  = "bank"
	PaymentMethodCash  = "cash"
	PaymentMethodOther = "other"
)

// PayPayrollRunRequest pays out an approved payroll run's net pay: everything
// still unpaid, or the payslips named.
type PayPayrollRunRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id"`
	PayrollRunID string `json:"payroll_run_id"`
	// PaymentAccountID is the bank/cash account paid from (id or account
	// code); blank uses the company's payroll cash/bank account.
	PaymentAccountID string `json:"payment_account_id,omitempty"`
	// PaymentDate (YYYY-MM-DD) dates the payment journal; blank is today.
	PaymentDate string `json:"payment_date,omitempty"`
	// PaymentID (a UUID the caller chooses) makes a retry safe; required to
	// pay only some of the payslips.
	PaymentID string `json:"payment_id,omitempty"`
	// PayslipIDs are the payslips to pay; blank pays every unpaid one.
	PayslipIDs []string `json:"payslip_ids,omitempty"`
	// PaymentMethod is bank, cash or other; blank is bank.
	PaymentMethod string `json:"payment_method,omitempty"`
	// Reference is the bank's or the receipt's number.
	Reference string `json:"reference,omitempty"`
}

// PayPayrollRunResult reports a payroll payment: the payslips it paid, their
// net pay, and what the run still owes. Paid is true once nothing is left.
type PayPayrollRunResult struct {
	Paid           bool    `json:"paid"`
	AlreadyPaid    bool    `json:"already_paid,omitempty"`
	Status         string  `json:"status,omitempty"`
	PaymentID      string  `json:"payment_id,omitempty"`
	PayslipCount   int     `json:"payslip_count"`
	TotalNetPay    float64 `json:"total_net_pay"`
	RemainingCount int     `json:"remaining_count,omitempty"`
	RemainingNet   float64 `json:"remaining_net,omitempty"`
	JournalEntryID string  `json:"journal_entry_id,omitempty"`
}

// PayslipPaymentFailedRequest records that a paid payslip's money came back
// (a refused transfer, uncollected cash). ReturnID (a UUID the caller chooses)
// makes a retry safe.
type PayslipPaymentFailedRequest struct {
	PayslipID string `json:"payslip_id"`
	ReturnID  string `json:"return_id"`
	Reason    string `json:"reason"`
	// ReturnDate (YYYY-MM-DD) is the day the money came back; blank is today.
	ReturnDate string `json:"return_date,omitempty"`
}

// PayslipPaymentFailedResult is the return and the run's status after it.
type PayslipPaymentFailedResult struct {
	ReturnID        string  `json:"return_id"`
	PayrollRunID    string  `json:"payroll_run_id"`
	RunStatus       string  `json:"run_status"`
	Amount          float64 `json:"amount"`
	JournalEntryID  string  `json:"journal_entry_id,omitempty"`
	AlreadyRecorded bool    `json:"already_recorded,omitempty"`
}

// PayrollBookingDateRequest moves the day a calculated run's cost is booked
// on, when the pay period is closed in the ledger.
type PayrollBookingDateRequest struct {
	TenantID     string `json:"tenant_id"`
	CompanyID    string `json:"company_id"`
	PayrollRunID string `json:"payroll_run_id"`
	AccrualDate  string `json:"accrual_date"`
}

// PayrollBookingDateResult is the day the run's cost will be booked on.
type PayrollBookingDateResult struct {
	AccrualDate string `json:"accrual_date"`
}
