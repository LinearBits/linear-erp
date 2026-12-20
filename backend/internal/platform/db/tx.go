package db

import (
	"context"
	"errors"
)

// ErrStaleSnapshot asks the transaction manager to run the whole transaction
// again, as a serialization failure does: the body learned that a row it needs
// was committed after its snapshot was taken.
var ErrStaleSnapshot = errors.New("a concurrent transaction committed first")

// Tx is a unit of work handed to a TxFunc.
type Tx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// TxFunc runs inside a transaction.
type TxFunc func(ctx context.Context, tx Tx) error

// TxManager runs functions inside database transactions.
type TxManager interface {
	WithTx(ctx context.Context, fn TxFunc) error
	// WithSerializableTx runs fn in a SERIALIZABLE transaction (finance journal posting).
	WithSerializableTx(ctx context.Context, fn TxFunc) error
}

// WithReadCommittedTx runs fn in a READ COMMITTED transaction of m, for a body
// that takes an advisory lock and then reads what the lock's previous holder
// wrote. At the pool's repeatable read that read would use a snapshot taken
// before the lock was granted. Joined to an outer transaction, or where m has
// no such transaction, it runs as [TxManager.WithTx] does.
func WithReadCommittedTx(ctx context.Context, m TxManager, fn TxFunc) error {
	if rc, ok := m.(interface {
		WithReadCommittedTx(ctx context.Context, fn TxFunc) error
	}); ok {
		return rc.WithReadCommittedTx(ctx, fn)
	}
	return m.WithTx(ctx, fn)
}
