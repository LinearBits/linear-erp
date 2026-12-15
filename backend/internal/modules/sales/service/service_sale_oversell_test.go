package service

import (
	"context"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// txLockKey carries the per-transaction lock holder so ListForUpdate can defer
// release of any row lock it acquires until the transaction commits/rolls back.
type txLockKeyType struct{}

var txLockKey txLockKeyType

// txLockHolder collects unlock callbacks for locks acquired during one tx and
// releases them when the transaction ends, mirroring how Postgres holds
// SELECT ... FOR UPDATE row locks until COMMIT.
type txLockHolder struct {
	mu      sync.Mutex
	unlocks []func()
}

func (h *txLockHolder) add(unlock func()) {
	h.mu.Lock()
	h.unlocks = append(h.unlocks, unlock)
	h.mu.Unlock()
}

func (h *txLockHolder) releaseAll() {
	h.mu.Lock()
	unlocks := h.unlocks
	h.unlocks = nil
	h.mu.Unlock()
	for i := len(unlocks) - 1; i >= 0; i-- {
		unlocks[i]()
	}
}

// lockingTxManager runs each callback under a fresh tx-lock holder and releases
// the holder's locks only after the callback returns, so concurrent callbacks
// serialize on any row they both FOR UPDATE-lock.
type lockingTxManager struct{}

func (lockingTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	holder := &txLockHolder{}
	ctx = context.WithValue(ctx, txLockKey, holder)
	defer holder.releaseAll()
	return fn(ctx, nil)
}

func (lockingTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return lockingTxManager{}.WithTx(ctx, fn)
}
