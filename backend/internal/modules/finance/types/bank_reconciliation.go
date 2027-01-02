package types

import "time"

// BankStatementLineInput is one statement line to import: Date YYYY-MM-DD,
// Amount money in (positive) or out (negative).
type BankStatementLineInput struct {
	Date        string  `json:"date"`
	Description string  `json:"description"`
	Reference   string  `json:"reference"`
	Amount      float64 `json:"amount"`
}

// ImportBankStatementRequest imports a statement into a bank or cash account
// (importBankStatement).
type ImportBankStatementRequest struct {
	AccountID string                   `json:"account_id"`
	Lines     []BankStatementLineInput `json:"lines"`
}

// ImportBankStatementResult counts the lines added and those already imported.
type ImportBankStatementResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
	// SignedOff lines were left out: the statement up to their date is
	// signed off.
	SignedOff int `json:"signed_off,omitempty"`
}

// BankReconciliationRequest asks for an account's reconciliation over
// [from, to] (YYYY-MM-DD; getBankReconciliation).
type BankReconciliationRequest struct {
	AccountID       string `json:"account_id"`
	From            string `json:"from"`
	To              string `json:"to"`
	PageSize        int    `json:"page_size,omitempty"`
	StatementOffset int    `json:"statement_offset,omitempty"`
	LedgerOffset    int    `json:"ledger_offset,omitempty"`
	StatementFilter string `json:"statement_filter,omitempty"`
	StatementSearch string `json:"statement_search,omitempty"`
	LedgerSearch    string `json:"ledger_search,omitempty"`
	OpenOnly        bool   `json:"open_only,omitempty"`
}

// BankReviewPage counts the whole period and the two filtered result sets.
type BankReviewPage struct {
	Size               int `json:"size"`
	Statements         int `json:"statements"`
	Matched            int `json:"matched"`
	Ledger             int `json:"ledger"`
	UnmatchedLedger    int `json:"unmatched_ledger"`
	Suggestions        int `json:"suggestions"`
	Rules              int `json:"rules"`
	FilteredStatements int `json:"filtered_statements"`
	FilteredLedger     int `json:"filtered_ledger"`
}

// BankReviewQuery describes the account and display filters for a read.
type BankReviewQuery struct {
	BankReconciliationRequest
	FromDate, ToDate       time.Time
	Decimals, EarlierLimit int
	HasRules               bool
}

// BankReviewLine carries the matching keys and a one-based position in the
// filtered list. Hidden lines have position zero but still reserve matches.
type BankReviewLine struct {
	ID, Reference, Description       string
	Date                             time.Time
	Amount                           float64
	Position                         int
	Ledger, Earlier, Matched, Offset bool
	HasStatement, HasLedger          bool
}

// BankMatchSuggestion pairs an unmatched statement line with the one
// unmatched ledger line of the same amount dated nearest to it.
type BankMatchSuggestion struct {
	StatementLineID string `json:"statement_line_id"`
	LedgerID        string `json:"ledger_id"`
}

// BankReconciliation is an account's statement lines and posted ledger lines
// over a period, with suggested matches. BookBalance is the ledger balance at
// the end of the period; UnmatchedStatement and UnmatchedLedger total what is
// not reconciled yet.
type BankReconciliation struct {
	Page           BankReviewPage      `json:"page"`
	CandidateLines []BankLedgerLine    `json:"candidate_lines,omitempty"`
	AccountID      string              `json:"account_id"`
	From           string              `json:"from"`
	To             string              `json:"to"`
	StatementLines []BankStatementLine `json:"statement_lines"`
	LedgerLines    []BankLedgerLine    `json:"ledger_lines"`
	// EarlierLines are the ledger lines dated before From that no statement
	// line is matched to yet: a cheque the bank paid a month later.
	EarlierLines []BankLedgerLine      `json:"earlier_lines"`
	Suggestions  []BankMatchSuggestion `json:"suggestions"`
	// RuleMatches are the unmatched lines a bank rule says how to post, but
	// for those whose amount an unmatched ledger line has.
	RuleMatches []BankRuleMatch `json:"rule_matches"`
	// SignedOffTo is the day the account's statements are signed off to
	// (YYYY-MM-DD), empty when none is.
	SignedOffTo        string  `json:"signed_off_to,omitempty"`
	BookBalance        float64 `json:"book_balance"`
	StatementTotal     float64 `json:"statement_total"`
	UnmatchedStatement float64 `json:"unmatched_statement"`
	UnmatchedLedger    float64 `json:"unmatched_ledger"`
}

// MatchBankStatementLineRequest matches a statement line to a posted ledger
// line on its account (matchBankStatementLine).
type MatchBankStatementLineRequest struct {
	StatementLineID string `json:"statement_line_id"`
	LedgerID        string `json:"ledger_id"`
}

// MatchBankStatementLinesRequest matches one statement line to the posted
// ledger lines it is made of (matchBankStatementLines). When they do not add
// up to it, or there are none, the difference is posted to
// DifferenceAccountID: the bank's fee, interest it paid.
type MatchBankStatementLinesRequest struct {
	StatementLineID     string   `json:"statement_line_id"`
	LedgerIDs           []string `json:"ledger_ids,omitempty"`
	DifferenceAccountID string   `json:"difference_account_id,omitempty"`
	DifferenceNote      string   `json:"difference_note,omitempty"`
}

// RemoveBankStatementLinesRequest takes back statement lines that were
// imported by mistake (removeBankStatementLines). A matched line is unmatched
// first.
type RemoveBankStatementLinesRequest struct {
	StatementLineIDs []string `json:"statement_line_ids"`
}

type RemoveBankStatementLinesResult struct {
	Removed int `json:"removed"`
}

// UnsettledCardSalesRequest asks for the card clearing lines dated in
// [From, To] (YYYY-MM-DD) that no payout has settled (getUnsettledCardSales).
type UnsettledCardSalesRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// UnsettledCardSales are card sales (positive) and refunds (negative) waiting
// for the processor's payout, oldest first. Truncated: there are more.
type UnsettledCardSales struct {
	Lines     []BankLedgerLine `json:"lines"`
	Total     float64          `json:"total"`
	Truncated bool             `json:"truncated"`
}

// SettleCardClearingRequest records a card processor's payout
// (settleCardClearing): the card clearing lines it paid, less its fee, arrive
// in a bank account. With StatementLineID the bank account, amount and date
// are the statement line's, and the line is matched to the payout; without it
// BankAccountID, ReceivedAmount and Date say them.
type SettleCardClearingRequest struct {
	StatementLineID string   `json:"statement_line_id,omitempty"`
	BankAccountID   string   `json:"bank_account_id,omitempty"`
	ReceivedAmount  float64  `json:"received_amount,omitempty"`
	Date            string   `json:"date,omitempty"`
	LedgerIDs       []string `json:"ledger_ids"`
	FeeAccountID    string   `json:"fee_account_id,omitempty"` // empty: the bank_charges posting account
	Reference       string   `json:"reference,omitempty"`
	Notes           string   `json:"notes,omitempty"`
	IdempotencyKey  string   `json:"idempotency_key"`
}

// UnmatchBankStatementLineRequest clears a statement line's match
// (unmatchBankStatementLine).
type UnmatchBankStatementLineRequest struct {
	StatementLineID string `json:"statement_line_id"`
}

// Directions of a bank rule: money in, money out, or either.
const (
	BankRuleAny = "any"
	BankRuleIn  = "in"
	BankRuleOut = "out"
)

// BankRule says which account a statement line whose text contains MatchText
// is posted to.
type BankRule struct {
	ID              string
	Name            string
	MatchText       string
	Direction       string
	TargetAccountID string
	TargetLabel     string
	Note            string
}

// BankRuleMatch is a statement line a rule says how to post.
type BankRuleMatch struct {
	StatementLineID string `json:"statement_line_id"`
	RuleID          string `json:"rule_id"`
	RuleName        string `json:"rule_name"`
	AccountID       string `json:"account_id"`
	AccountLabel    string `json:"account_label"`
	Note            string `json:"note,omitempty"`
}
