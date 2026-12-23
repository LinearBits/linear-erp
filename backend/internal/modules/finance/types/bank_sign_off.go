package types

import "time"

const (
	BankSignOffCompleted = "completed"
	BankSignOffReopened  = "reopened"
)

// BankSignOffRequest signs a bank statement off, or previews it
// (getBankSignOff, completeBankSignOff). PeriodStart, OpeningBalance and
// EarlierLedgerIDs are for an account's first sign-off; a later one starts the
// day after the last, from its closing balance.
type BankSignOffRequest struct {
	AccountID      string   `json:"account_id"`
	StatementDate  string   `json:"statement_date"` // YYYY-MM-DD, the statement's last day
	PeriodStart    string   `json:"period_start,omitempty"`
	OpeningBalance *float64 `json:"opening_balance,omitempty"`
	ClosingBalance *float64 `json:"closing_balance,omitempty"`
	// EarlierLedgerIDs are ledger lines dated before PeriodStart that the bank
	// had not shown by then: a cheque not paid in yet.
	EarlierLedgerIDs []string `json:"earlier_ledger_ids,omitempty"`
	Notes            string   `json:"notes,omitempty"`
}

// ReopenBankSignOffRequest takes back an account's last sign-off
// (reopenBankSignOff).
type ReopenBankSignOffRequest struct {
	SignOffID string `json:"sign_off_id"`
	Reason    string `json:"reason"`
}

// BankSignOffPreview is a statement against the books on its last day.
// Balances are debits less credits: money the company has is positive, what it
// owes on a card negative. Ready says it can be signed off: every statement
// line matched, OpeningBalance + StatementTotal = ClosingBalance, and
// ClosingBalance + OutstandingTotal = BookBalance.
type BankSignOffPreview struct {
	AccountID        string   `json:"account_id"`
	PeriodStart      string   `json:"period_start"`
	StatementDate    string   `json:"statement_date"`
	OpeningBalance   float64  `json:"opening_balance"`
	StatementTotal   float64  `json:"statement_total"`
	StatementLines   int      `json:"statement_lines"`
	UnmatchedLines   int      `json:"unmatched_lines"`
	ExpectedClosing  float64  `json:"expected_closing"`
	ClosingBalance   *float64 `json:"closing_balance,omitempty"`
	BookBalance      float64  `json:"book_balance"`
	OutstandingTotal float64  `json:"outstanding_total"`
	// Difference is BookBalance less OutstandingTotal less the closing
	// balance (the expected one until one is given): what nothing explains.
	Difference  float64               `json:"difference"`
	Outstanding []OutstandingBankLine `json:"outstanding"`
	// Earlier are the unmatched ledger lines dated before the first
	// sign-off's start, to say which the bank had not shown yet.
	Earlier []BankLedgerLine `json:"earlier"`
	// Previous is the last completed sign-off, nil for an account's first.
	Previous *BankSignOff `json:"previous,omitempty"`
	Ready    bool         `json:"ready"`
}

// OutstandingBankLine is a ledger line that makes the books differ from the
// statement: one the bank had not shown by the statement date, or (Later) one
// booked after it, whose Amount is then turned round.
type OutstandingBankLine struct {
	LedgerID      string  `json:"ledger_id"`
	JournalID     string  `json:"journal_id"`
	JournalNumber string  `json:"journal_number"`
	Date          string  `json:"date"`
	Description   string  `json:"description"`
	Reference     string  `json:"reference"`
	Amount        float64 `json:"amount"`
	Later         bool    `json:"later,omitempty"`
}

// BankSignOff is one signed-off statement of an account.
type BankSignOff struct {
	ID               string                `json:"id"`
	TenantID         string                `json:"tenant_id"`
	CompanyID        string                `json:"company_id"`
	AccountID        string                `json:"account_id"`
	PeriodStart      time.Time             `json:"period_start"`
	StatementDate    time.Time             `json:"statement_date"`
	OpeningBalance   float64               `json:"opening_balance"`
	ClosingBalance   float64               `json:"closing_balance"`
	StatementTotal   float64               `json:"statement_total"`
	StatementLines   int                   `json:"statement_lines"`
	BookBalance      float64               `json:"book_balance"`
	OutstandingTotal float64               `json:"outstanding_total"`
	Outstanding      []OutstandingBankLine `json:"outstanding,omitempty"`
	EarlierLedgerIDs []string              `json:"earlier_ledger_ids,omitempty"`
	Notes            string                `json:"notes"`
	Status           string                `json:"status"`
	CompletedAt      time.Time             `json:"completed_at"`
	CompletedByID    string                `json:"completed_by_id,omitempty"`
	ReopenedAt       *time.Time            `json:"reopened_at,omitempty"`
	ReopenedByID     string                `json:"reopened_by_id,omitempty"`
	ReopenReason     string                `json:"reopen_reason,omitempty"`
}

// OutstandingBankLinesQuery asks for the ledger lines an account's books and
// its statement up to To differ by. Lines dated before Start count only when
// the bank showed them later (they are matched), when EarlierLedgerIDs names
// them, or when they were posted after PostedAfter, the first sign-off.
type OutstandingBankLinesQuery struct {
	AccountID        string
	Start, To        time.Time
	EarlierLedgerIDs []string
	PostedAfter      *time.Time
	Limit            int
}
