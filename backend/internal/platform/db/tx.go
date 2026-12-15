package db

import "context"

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
