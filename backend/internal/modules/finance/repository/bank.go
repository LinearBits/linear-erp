package repository

import (
	"context"
	"time"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// BankRepository keeps imported bank statements, what each of their lines is
// matched to in the ledger, and money moved between the company's accounts.
type BankRepository interface {
	InsertBankStatementLines(ctx context.Context, tenantID, companyID string, lines []financetypes.BankStatementLine) (int, error)
	BankStatementLines(ctx context.Context, tenantID, companyID, accountID string, from, to time.Time) ([]financetypes.BankStatementLine, error)
	LockBankStatementLine(ctx context.Context, tenantID, companyID, id string) (*financetypes.BankStatementLine, error)
	// DeleteUnmatchedBankStatementLines returns how many of ids it removed;
	// a matched line stays.
	DeleteUnmatchedBankStatementLines(ctx context.Context, tenantID, companyID string, ids []string) (int, error)

	// BankStatementMatches are the ledger lines each statement line is
	// matched to, by statement line.
	BankStatementMatches(ctx context.Context, tenantID, companyID string, lineIDs []string) (map[string][]financetypes.BankStatementMatch, error)
	// SetBankStatementMatch matches an unmatched statement line to ledger
	// lines, one of which may be the difference the match posted.
	SetBankStatementMatch(ctx context.Context, tenantID, companyID, lineID string, ledgerIDs []string, differenceLedgerID, userID string) error
	ClearBankStatementMatch(ctx context.Context, tenantID, companyID, lineID string) error
	LockBankStatementLinesOfJournal(ctx context.Context, tenantID, companyID, journalID string) ([]financetypes.BankStatementLine, error)

	WalkBankReview(ctx context.Context, tenantID, companyID string, query financetypes.BankReviewQuery,
		visit func(financetypes.BankReviewLine) error) error
	BankStatementLinesByID(ctx context.Context, tenantID, companyID, accountID string, ids []string) ([]financetypes.BankStatementLine, error)
	BankLedgerLinesByID(ctx context.Context, tenantID, companyID, accountID string, ledgerIDs []string) ([]financetypes.BankLedgerLine, error)
	BankLedgerLinesOfJournal(ctx context.Context, tenantID, companyID, accountID, journalID string) ([]financetypes.BankLedgerLine, error)
	// UnmatchedBankLedgerLinesBefore are the newest limit unmatched lines
	// dated before a day, oldest first.
	UnmatchedBankLedgerLinesBefore(ctx context.Context, tenantID, companyID, accountID string, before time.Time, limit int) ([]financetypes.BankLedgerLine, error)

	ActiveBankRules(ctx context.Context, tenantID, companyID, accountID string) ([]financetypes.BankRule, error)

	// CompletedBankSignOffs are an account's first and last completed
	// sign-offs, nil when it has none.
	CompletedBankSignOffs(ctx context.Context, tenantID, companyID, accountID string) (first, last *financetypes.BankSignOff, err error)
	LockBankSignOff(ctx context.Context, tenantID, companyID, id string) (*financetypes.BankSignOff, error)
	InsertBankSignOff(ctx context.Context, b *financetypes.BankSignOff) error
	MarkBankSignOffReopened(ctx context.Context, b *financetypes.BankSignOff) error
	// OutstandingBankLines are the ledger lines that make the books differ
	// from the statement on a day.
	OutstandingBankLines(ctx context.Context, tenantID, companyID string, q financetypes.OutstandingBankLinesQuery) ([]financetypes.BankLedgerLine, error)

	// Card clearing lines no payout has settled yet.
	UnsettledCardLines(ctx context.Context, tenantID, companyID string, from, to time.Time, limit int) ([]financetypes.BankLedgerLine, error)
	UnsettledCardLinesByID(ctx context.Context, tenantID, companyID string, ledgerIDs []string) ([]financetypes.BankLedgerLine, error)
	InsertCardSettlementLines(ctx context.Context, tenantID, companyID, transferID string, ledgerIDs []string) error
	// CardSettlementLines are the ledger lines a standing payout settled.
	CardSettlementLines(ctx context.Context, tenantID, companyID, transferID string) ([]string, error)
	DeleteCardSettlementLines(ctx context.Context, tenantID, companyID, transferID string) error

	InsertFundTransfer(ctx context.Context, t *financetypes.FundTransfer) error
	LockFundTransfer(ctx context.Context, tenantID, companyID, id string) (*financetypes.FundTransfer, error)
	MarkFundTransferVoided(ctx context.Context, t *financetypes.FundTransfer) error
}
