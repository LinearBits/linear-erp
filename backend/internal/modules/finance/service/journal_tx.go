package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func (s *DefaultService) withTx(ctx context.Context, fn db.TxFunc) error {
	return s.txMgr.WithTx(ctx, fn)
}

// withJournalPostingTx runs ledger mutations under SERIALIZABLE isolation so concurrent
// journal postings cannot drift balances (ERP-A-03 / finance.journal.isolation).
func (s *DefaultService) withJournalPostingTx(ctx context.Context, fn db.TxFunc) error {
	err := s.txMgr.WithSerializableTx(ctx, fn)
	if db.TxFromContext(ctx) != nil || !pgerr.IsUniqueViolationOf(err, "ux_journals_dedupe_key") {
		return err
	}
	// The failed transaction has rolled back; the winner is visible to the
	// shared dedupe check when the callback runs again.
	return s.txMgr.WithSerializableTx(ctx, fn)
}
