package repomock

import (
	"context"
	"time"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// bankNoOp is a finance.BankRepository with nothing imported, nothing to
// match and no transfer.
type bankNoOp struct{}

func (bankNoOp) InsertBankStatementLines(_ context.Context, _, _ string, lines []financetypes.BankStatementLine) (int, error) {
	return len(lines), nil
}

func (bankNoOp) BankStatementLines(context.Context, string, string, string, time.Time, time.Time) ([]financetypes.BankStatementLine, error) {
	return nil, nil
}

func (bankNoOp) LockBankStatementLine(context.Context, string, string, string) (*financetypes.BankStatementLine, error) {
	return nil, nil
}

func (bankNoOp) DeleteUnmatchedBankStatementLines(context.Context, string, string, []string) (int, error) {
	return 0, nil
}

func (bankNoOp) BankStatementMatches(context.Context, string, string, []string) (map[string][]financetypes.BankStatementMatch, error) {
	return nil, nil
}

func (bankNoOp) SetBankStatementMatch(context.Context, string, string, string, []string, string, string) error {
	return nil
}

func (bankNoOp) ClearBankStatementMatch(context.Context, string, string, string) error { return nil }

func (bankNoOp) LockBankStatementLinesOfJournal(context.Context, string, string, string) ([]financetypes.BankStatementLine, error) {
	return nil, nil
}

func (bankNoOp) WalkBankReview(context.Context, string, string, financetypes.BankReviewQuery,
	func(financetypes.BankReviewLine) error) error {
	return nil
}

func (bankNoOp) BankStatementLinesByID(context.Context, string, string, string, []string) ([]financetypes.BankStatementLine, error) {
	return nil, nil
}

func (bankNoOp) BankLedgerLinesByID(context.Context, string, string, string, []string) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (bankNoOp) BankLedgerLinesOfJournal(context.Context, string, string, string, string) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (bankNoOp) UnmatchedBankLedgerLinesBefore(context.Context, string, string, string, time.Time, int) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (bankNoOp) UnsettledCardLines(context.Context, string, string, time.Time, time.Time, int) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (bankNoOp) UnsettledCardLinesByID(context.Context, string, string, []string) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (bankNoOp) CardSettlementLines(context.Context, string, string, string) ([]string, error) {
	return nil, nil
}

func (bankNoOp) InsertCardSettlementLines(context.Context, string, string, string, []string) error {
	return nil
}

func (bankNoOp) DeleteCardSettlementLines(context.Context, string, string, string) error { return nil }

func (bankNoOp) InsertFundTransfer(context.Context, *financetypes.FundTransfer) error { return nil }

func (bankNoOp) LockFundTransfer(context.Context, string, string, string) (*financetypes.FundTransfer, error) {
	return nil, nil
}

func (bankNoOp) MarkFundTransferVoided(context.Context, *financetypes.FundTransfer) error { return nil }

func (bankNoOp) CompletedBankSignOffs(context.Context, string, string, string) (first, last *financetypes.BankSignOff, err error) {
	return nil, nil, nil
}

func (bankNoOp) LockBankSignOff(context.Context, string, string, string) (*financetypes.BankSignOff, error) {
	return nil, nil
}

func (bankNoOp) InsertBankSignOff(context.Context, *financetypes.BankSignOff) error { return nil }

func (bankNoOp) MarkBankSignOffReopened(context.Context, *financetypes.BankSignOff) error { return nil }

func (bankNoOp) OutstandingBankLines(context.Context, string, string, financetypes.OutstandingBankLinesQuery) ([]financetypes.BankLedgerLine, error) {
	return nil, nil
}

func (bankNoOp) ActiveBankRules(context.Context, string, string, string) ([]financetypes.BankRule, error) {
	return nil, nil
}
