package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// stubTx implements pgx.Tx with no-op methods sufficient for testing.
type stubTx struct {
	pgx.Tx
	rollbackErr error
}

func (s stubTx) Commit(_ context.Context) error   { return nil }
func (s stubTx) Rollback(_ context.Context) error { return s.rollbackErr }
func (s stubTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

// stubPool implements db.Pool with a configurable Begin that returns stubTx.
type stubPool struct {
	db.Pool
	beginErr error
	lastOpts pgx.TxOptions
}

func (p *stubPool) Begin(_ context.Context) (pgx.Tx, error) {
	if p.beginErr != nil {
		return nil, p.beginErr
	}
	return stubTx{}, nil
}

func (p *stubPool) BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error) {
	p.lastOpts = opts
	return p.Begin(ctx)
}

func newSerializationError() error {
	return &pgconn.PgError{Code: "40001", Message: "could not serialize access"}
}

func newDeadlockError() error {
	return &pgconn.PgError{Code: "40P01", Message: "deadlock detected"}
}

func TestIsRetryableTxError(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		retryable bool
	}{
		{"serialization failure", newSerializationError(), true},
		{"deadlock detected", newDeadlockError(), true},
		{"stale snapshot", fmt.Errorf("create: %w", db.ErrStaleSnapshot), true},
		{"unique violation (not retryable)", &pgconn.PgError{Code: "23505", Message: "unique violation"}, false},
		{"non-pg error", errors.New("connection refused"), false},
		{"nil error", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsRetryableTxError(tt.err)
			assert.Equal(t, tt.retryable, got)
		})
	}
}

func TestRetryOnSerializationFailure_RetriesIdempotentStatement(t *testing.T) {
	var calls int32
	err := RetryOnSerializationFailure(context.Background(), func() error {
		if atomic.AddInt32(&calls, 1) < 3 {
			return newSerializationError()
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, int32(3), atomic.LoadInt32(&calls))
}

func TestRetryOnSerializationFailure_NoRetryOnOtherErrors(t *testing.T) {
	nonRetryable := errors.New("constraint violation")
	var calls int32
	err := RetryOnSerializationFailure(context.Background(), func() error {
		atomic.AddInt32(&calls, 1)
		return nonRetryable
	})
	require.ErrorIs(t, err, nonRetryable)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestRetryOnSerializationFailure_ExhaustsRetries(t *testing.T) {
	var calls int32
	err := RetryOnSerializationFailure(context.Background(), func() error {
		atomic.AddInt32(&calls, 1)
		return newSerializationError()
	})
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr))
	assert.Equal(t, "40001", pgErr.Code)
	assert.Equal(t, int32(defaultTxRetryAttempts), atomic.LoadInt32(&calls))
}

func TestRetryOnSerializationFailure_RespectsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var calls int32
	err := RetryOnSerializationFailure(ctx, func() error {
		atomic.AddInt32(&calls, 1)
		cancel()
		return newSerializationError()
	})
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestWithTxRetry_Success(t *testing.T) {
	pool := &stubPool{}
	var calls int32
	err := WithTxRetry(context.Background(), pool, func(_ pgx.Tx) error {
		atomic.AddInt32(&calls, 1)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestWithTxRetry_RetriesOnSerializationError(t *testing.T) {
	pool := &stubPool{}
	var calls int32
	err := WithTxRetry(context.Background(), pool, func(_ pgx.Tx) error {
		n := atomic.AddInt32(&calls, 1)
		if n < 3 {
			return newSerializationError()
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, int32(3), atomic.LoadInt32(&calls))
}

func TestWithTxRetry_RetriesOnDeadlockError(t *testing.T) {
	pool := &stubPool{}
	var calls int32
	err := WithTxRetry(context.Background(), pool, func(_ pgx.Tx) error {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			return newDeadlockError()
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, int32(2), atomic.LoadInt32(&calls))
}

func TestWithTxRetry_NoRetryOnNonRetryableError(t *testing.T) {
	pool := &stubPool{}
	nonRetryable := errors.New("constraint violation")
	var calls int32
	err := WithTxRetry(context.Background(), pool, func(_ pgx.Tx) error {
		atomic.AddInt32(&calls, 1)
		return nonRetryable
	})
	require.ErrorIs(t, err, nonRetryable)
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls))
}

func TestWithTxRetry_ExhaustsRetries(t *testing.T) {
	pool := &stubPool{}
	var calls int32
	err := WithTxRetry(context.Background(), pool, func(_ pgx.Tx) error {
		atomic.AddInt32(&calls, 1)
		return newSerializationError()
	})
	require.Error(t, err)
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr))
	assert.Equal(t, "40001", pgErr.Code)
	assert.Equal(t, int32(defaultTxRetryAttempts), atomic.LoadInt32(&calls))
}

func TestWithTxRetry_RespectsContextCancellation(t *testing.T) {
	pool := &stubPool{}
	ctx, cancel := context.WithCancel(context.Background())
	var calls int32
	err := WithTxRetry(ctx, pool, func(_ pgx.Tx) error {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			cancel()
			return newSerializationError()
		}
		return nil
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestWithTxRetry_ExponentialBackoff(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping backoff timing test in short mode")
	}

	pool := &stubPool{}
	var timestamps []time.Time
	err := WithTxRetry(context.Background(), pool, func(_ pgx.Tx) error {
		timestamps = append(timestamps, time.Now())
		if len(timestamps) < defaultTxRetryAttempts {
			return newSerializationError()
		}
		return nil
	})
	require.NoError(t, err)
	require.Len(t, timestamps, defaultTxRetryAttempts)

	// Backoff is jittered (range [base/2, base)) and doubles each attempt, so
	// gap1 ∈ ~[12.5,25)ms and gap2 ∈ ~[25,50)ms. We can't assert a strict
	// ratio (jitter can make them close), but the second gap must clear the
	// jittered lower bound of the doubled base (~25ms minus CI tolerance).
	if len(timestamps) >= 3 {
		gap2 := timestamps[2].Sub(timestamps[1])
		assert.GreaterOrEqual(t, gap2, 20*time.Millisecond,
			"second backoff gap should reflect the doubled, jittered base: gap2=%v", gap2)
	}
}

func TestWithTxRetry_BeginError(t *testing.T) {
	beginErr := errors.New("pool exhausted")
	pool := &stubPool{beginErr: beginErr}
	err := WithTxRetry(context.Background(), pool, func(_ pgx.Tx) error {
		t.Fatal("fn should not be called when Begin fails")
		return nil
	})
	require.Error(t, err)
}

func TestWithTx_DelegatesToRetry(t *testing.T) {
	pool := &stubPool{}
	var called bool
	err := WithTx(context.Background(), pool, func(_ pgx.Tx) error {
		called = true
		return nil
	})
	require.NoError(t, err)
	assert.True(t, called)
}

func TestWithSerializableTx_UsesSerializableIsolation(t *testing.T) {
	pool := &stubPool{}
	err := WithSerializableTx(context.Background(), pool, func(_ pgx.Tx) error {
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, pgx.Serializable, pool.lastOpts.IsoLevel)
}

// stubPoolWithRollbackErr returns a stub pool that produces transactions
// with configurable rollback errors.
type stubPoolWithRollbackErr struct {
	db.Pool
	rollbackErr error
}

func (p *stubPoolWithRollbackErr) Begin(_ context.Context) (pgx.Tx, error) {
	return stubTx{rollbackErr: p.rollbackErr}, nil
}

func (p *stubPoolWithRollbackErr) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func TestWithTxOnce_RollbackErrorAfterFnError(t *testing.T) {
	// When the function returns an error, rollback is called but any rollback
	// error should be logged, not lost. The original function error is returned.
	rollbackErr := errors.New("rollback failed: transaction already aborted")
	pool := &stubPoolWithRollbackErr{rollbackErr: rollbackErr}
	fnErr := errors.New("function error")
	err := WithTxOnce(context.Background(), pool, func(_ pgx.Tx) error {
		return fnErr
	})
	// Should return the original function error, not the rollback error
	require.ErrorIs(t, err, fnErr)
}

func TestWithTxOnce_SuccessSkipsRollbackAfterCommit(t *testing.T) {
	// After a successful commit, defer must not attempt rollback (real pgx tx
	// returns "tx is closed" and previously produced spurious warnings).
	rollbackErr := errors.New("tx is closed")
	pool := &stubPoolWithRollbackErr{rollbackErr: rollbackErr}
	err := WithTxOnce(context.Background(), pool, func(_ pgx.Tx) error {
		return nil
	})
	require.NoError(t, err)
}

// trackingTx records whether Commit/Rollback were invoked so TxManager.WithTx
// branch behavior can be asserted.
type trackingTx struct {
	pgx.Tx
	committed  int32
	rolledBack int32
	commitErr  error
}

func (t *trackingTx) Commit(_ context.Context) error {
	atomic.AddInt32(&t.committed, 1)
	return t.commitErr
}

func (t *trackingTx) Rollback(_ context.Context) error {
	atomic.AddInt32(&t.rolledBack, 1)
	return nil
}

func (t *trackingTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

// trackingPool hands out a single trackingTx so the test can inspect it.
type trackingPool struct {
	db.Pool
	tx *trackingTx
}

func (p *trackingPool) Begin(_ context.Context) (pgx.Tx, error) {
	return p.tx, nil
}

func (p *trackingPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func TestTxManager_WithTx_FreshCommitOnSuccess(t *testing.T) {
	tx := &trackingTx{}
	mgr := NewTxManager(&trackingPool{tx: tx})
	var ran bool
	err := mgr.WithTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		ran = true
		// fn should be able to find the active tx in context.
		assert.NotNil(t, db.TxFromContext(ctx), "fn must see the active tx in context")
		return nil
	})
	require.NoError(t, err)
	assert.True(t, ran)
	assert.Equal(t, int32(1), atomic.LoadInt32(&tx.committed), "expected exactly one commit")
	assert.Equal(t, int32(0), atomic.LoadInt32(&tx.rolledBack), "expected no rollback on success")
}

func TestTxManager_WithTx_FreshRollbackOnError(t *testing.T) {
	tx := &trackingTx{}
	mgr := NewTxManager(&trackingPool{tx: tx})
	fnErr := errors.New("boom")
	err := mgr.WithTx(context.Background(), func(_ context.Context, _ db.Tx) error {
		return fnErr
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, fnErr)
	assert.Equal(t, int32(0), atomic.LoadInt32(&tx.committed), "expected no commit on error")
	assert.Equal(t, int32(1), atomic.LoadInt32(&tx.rolledBack), "expected exactly one rollback on error")
}

func TestTxManager_AfterCommitHooksFollowOuterTransaction(t *testing.T) {
	tx := &trackingTx{}
	mgr := NewTxManager(&trackingPool{tx: tx})
	called := 0
	err := mgr.WithTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		if err := mgr.WithTx(ctx, func(inner context.Context, _ db.Tx) error {
			if !db.AfterCommit(inner, func() { called++ }) {
				t.Fatal("nested transaction lost commit hooks")
			}
			return nil
		}); err != nil {
			return err
		}
		if called != 0 {
			t.Fatal("hook ran before the outer transaction committed")
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, called)
	assert.Equal(t, int32(1), atomic.LoadInt32(&tx.committed))

	called = 0
	err = mgr.WithTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		if !db.AfterCommit(ctx, func() { called++ }) {
			t.Fatal("transaction lost commit hooks")
		}
		return errors.New("roll back")
	})
	require.Error(t, err)
	assert.Equal(t, 0, called, "a rollback must discard commit hooks")

	failedCommit := &trackingTx{commitErr: errors.New("commit failed")}
	mgr = NewTxManager(&trackingPool{tx: failedCommit})
	err = mgr.WithTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		if !db.AfterCommit(ctx, func() { called++ }) {
			t.Fatal("transaction lost commit hooks")
		}
		return nil
	})
	require.Error(t, err)
	assert.Equal(t, 0, called, "a failed commit must discard commit hooks")
}

func TestTxManager_WithTx_JoinBranchDoesNotCommitOuter(t *testing.T) {
	// When an active tx is already present in context, WithTx must join it:
	// run fn on the same tx WITHOUT committing or rolling back (the owner of
	// the outer tx is responsible for that).
	tx := &trackingTx{}
	mgr := NewTxManager(&trackingPool{tx: tx})
	ctx := db.ContextWithTx(context.Background(), tx)

	var ran bool
	err := mgr.WithTx(ctx, func(_ context.Context, _ db.Tx) error {
		ran = true
		return nil
	})
	require.NoError(t, err)
	assert.True(t, ran)
	assert.Equal(t, int32(0), atomic.LoadInt32(&tx.committed), "join branch must not commit the outer tx")
	assert.Equal(t, int32(0), atomic.LoadInt32(&tx.rolledBack), "join branch must not roll back the outer tx")
}

func TestTxManager_WithTx_JoinBranchPropagatesInnerError(t *testing.T) {
	tx := &trackingTx{}
	mgr := NewTxManager(&trackingPool{tx: tx})
	ctx := db.ContextWithTx(context.Background(), tx)
	innerErr := errors.New("inner failed")

	err := mgr.WithTx(ctx, func(_ context.Context, _ db.Tx) error {
		return innerErr
	})
	// Inner error propagates unwrapped, and the manager neither commits nor
	// rolls back the outer tx (no silent commit of a poisoned tx).
	require.ErrorIs(t, err, innerErr)
	assert.Equal(t, int32(0), atomic.LoadInt32(&tx.committed))
	assert.Equal(t, int32(0), atomic.LoadInt32(&tx.rolledBack))
}

func TestTxManager_WithTx_PanicInFnRollsBack(t *testing.T) {
	// A panic inside fn must still trigger rollback (via WithTxOnce's deferred
	// rollback) and re-propagate.
	tx := &trackingTx{}
	mgr := NewTxManager(&trackingPool{tx: tx})

	require.Panics(t, func() {
		_ = mgr.WithTx(context.Background(), func(_ context.Context, _ db.Tx) error {
			panic("boom in fn")
		})
	})
	assert.Equal(t, int32(0), atomic.LoadInt32(&tx.committed), "panic must not commit")
	assert.Equal(t, int32(1), atomic.LoadInt32(&tx.rolledBack), "panic must trigger rollback")
}
