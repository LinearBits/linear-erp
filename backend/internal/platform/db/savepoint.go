package db

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
)

var savepointSeq atomic.Uint64

// WithSavepoint runs fn in a savepoint of the transaction in ctx, so a step
// the caller can do without is undone alone when it fails: a statement error
// aborts a Postgres transaction, and what fn wrote before failing must not
// stay. An error fn swallowed still leaves the savepoint aborted: releasing it
// fails then, and it is rolled back too. What fn wants done after the commit
// (AfterCommit) is undone with it. Without a transaction fn just runs.
func WithSavepoint(ctx context.Context, fn func(context.Context) error) error {
	tx := TxFromContext(ctx)
	if tx == nil {
		return fn(ctx)
	}
	outer, collects := ctx.Value(commitHooksKey{}).(*CommitHooks)
	var step *CommitHooks
	stepCtx := ctx
	if collects {
		stepCtx, step = ContextWithCommitHooks(ctx)
	}
	name := fmt.Sprintf("step_sp_%d", savepointSeq.Add(1))
	if _, err := tx.Exec(ctx, "SAVEPOINT "+name); err != nil {
		return fmt.Errorf("begin savepoint: %w", err)
	}
	rollback := func(cause error) error {
		if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT "+name); err != nil {
			return errors.Join(cause, fmt.Errorf("rollback savepoint: %w", err))
		}
		return cause
	}
	if err := fn(stepCtx); err != nil {
		return rollback(err)
	}
	if _, err := tx.Exec(ctx, "RELEASE SAVEPOINT "+name); err != nil {
		return rollback(fmt.Errorf("release savepoint: %w", err))
	}
	if collects {
		outer.join(step)
	}
	return nil
}
