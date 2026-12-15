package types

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
}

// BankReconciliationRequest asks for an account's reconciliation over
// [from, to] (YYYY-MM-DD; getBankReconciliation).
type BankReconciliationRequest struct {
	AccountID string `json:"account_id"`
	From      string `json:"from"`
	To        string `json:"to"`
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
	AccountID          string                `json:"account_id"`
	From               string                `json:"from"`
	To                 string                `json:"to"`
	StatementLines     []BankStatementLine   `json:"statement_lines"`
	LedgerLines        []BankLedgerLine      `json:"ledger_lines"`
	Suggestions        []BankMatchSuggestion `json:"suggestions"`
	BookBalance        float64               `json:"book_balance"`
	StatementTotal     float64               `json:"statement_total"`
	UnmatchedStatement float64               `json:"unmatched_statement"`
	UnmatchedLedger    float64               `json:"unmatched_ledger"`
}

// MatchBankStatementLineRequest matches a statement line to a posted ledger
// line on its account (matchBankStatementLine).
type MatchBankStatementLineRequest struct {
	StatementLineID string `json:"statement_line_id"`
	LedgerID        string `json:"ledger_id"`
}

// UnmatchBankStatementLineRequest clears a statement line's match
// (unmatchBankStatementLine).
type UnmatchBankStatementLineRequest struct {
	StatementLineID string `json:"statement_line_id"`
}
