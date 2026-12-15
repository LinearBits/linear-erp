package features

import (
	"context"
	"sync"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

var (
	flagTxMu  sync.RWMutex
	flagTxMgr db.TxManager
)

// UseTxManager makes every flag save run in one transaction that locks the
// feature_flags rows it rewrites, so two saves at once both keep their flags
// instead of the later one writing back what it read before the other saved.
// Without one (unit tests) a save runs without a transaction.
func UseTxManager(txMgr db.TxManager) {
	flagTxMu.Lock()
	flagTxMgr = txMgr
	flagTxMu.Unlock()
}

func currentFlagTxManager() db.TxManager {
	flagTxMu.RLock()
	defer flagTxMu.RUnlock()
	return flagTxMgr
}

// inFlagTx runs write in a transaction. Two first saves of a company both
// insert its row and one hits the unique index: that save runs once more and
// then finds, locks and merges into the row the other one created.
func inFlagTx(ctx context.Context, write func(context.Context) error) error {
	txMgr := currentFlagTxManager()
	if txMgr == nil {
		return write(ctx)
	}
	run := func() error {
		return txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error { return write(txCtx) })
	}
	err := run()
	if err != nil && pgerr.IsUniqueViolation(err) && db.TxFromContext(ctx) == nil {
		err = run()
	}
	return err
}
