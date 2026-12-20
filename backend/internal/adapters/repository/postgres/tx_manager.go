package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var (
	// txTotal counts transactions run through TxManager.WithTx by final result
	// (committed, rolled_back). The nested/join branch is excluded since its
	// commit/rollback is owned by the outer WithTx.
	txTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "linearbits_repo_tx_total",
		Help: "Total transactions run through TxManager.WithTx by result.",
	}, []string{"result"})

	// txDuration records end-to-end WithTx duration (including retries).
	txDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "linearbits_repo_tx_duration_seconds",
		Help:    "TxManager.WithTx duration in seconds, including retries.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0},
	})
)

// TxManager implements domain.TxManager using pgx transactions.
type TxManager struct {
	db db.Pool
}

// NewTxManager creates a transaction manager backed by the given pool.
func NewTxManager(pool db.Pool) *TxManager {
	return &TxManager{db: pool}
}

type pgxTx struct {
	tx pgx.Tx
}

func (t *pgxTx) Commit(ctx context.Context) error   { return t.tx.Commit(ctx) }
func (t *pgxTx) Rollback(ctx context.Context) error { return t.tx.Rollback(ctx) }
func (t *pgxTx) PgxTx() pgx.Tx                      { return t.tx }

type txExecutionPlan struct {
	run func(context.Context, db.Pool, func(pgx.Tx) error) error
	// serializable marks a plan whose caller relies on SERIALIZABLE isolation.
	serializable bool
}

// WithTx runs fn inside a database transaction.
// the transaction is rolled back; otherwise it is committed.
// Prefer WithTx for all multi-step repository work; repositories should use
// [Querier] inside fn so reads/writes join the same transaction.
func (m *TxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return m.execute(ctx, txExecutionPlan{run: WithTxRetry}, fn)
}

// WithSerializableTx runs fn inside a SERIALIZABLE transaction for finance journal posting.
func (m *TxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.execute(ctx, txExecutionPlan{run: WithSerializableTx, serializable: true}, fn)
}

// WithReadCommittedTx runs fn inside a READ COMMITTED transaction: see
// [db.WithReadCommittedTx].
func (m *TxManager) WithReadCommittedTx(ctx context.Context, fn db.TxFunc) error {
	return m.execute(ctx, txExecutionPlan{run: func(ctx context.Context, pool db.Pool, fn func(pgx.Tx) error) error {
		return WithTxRetryOptions(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, fn)
	}}, fn)
}

func (m *TxManager) execute(ctx context.Context, plan txExecutionPlan, fn db.TxFunc) error {
	if tx := db.TxFromContext(ctx); tx != nil {
		// Nested/join branch: fn participates in the outer transaction. Commit
		// and rollback are owned by the outer WithTx, so it is not counted or
		// timed here as an independent transaction.
		wrapped := &pgxTx{tx: tx}
		if plan.serializable {
			// The outer transaction already fixed its isolation level, so a
			// nested "serializable" section (e.g. a journal posted from inside a
			// sale/void/return tx) would silently run at READ COMMITTED.
			// Serialize such sections per tenant/company with a transaction-
			// scoped advisory lock so concurrent postings cannot interleave.
			scope := tenant.FromContext(ctx)
			if _, err := tx.Exec(ctx,
				"SELECT pg_advisory_xact_lock(hashtextextended('serializable-section:' || $1::text || ':' || $2::text, 0))",
				scope.TenantID, scope.CompanyID,
			); err != nil {
				return fmt.Errorf("acquire serializable-section lock: %w", err)
			}
		}
		return fn(ctx, wrapped)
	}
	start := time.Now()
	var committedHooks *db.CommitHooks
	err := plan.run(ctx, m.db, func(tx pgx.Tx) error {
		if rlsErr := tenant.ApplyRLSSession(ctx, tx); rlsErr != nil {
			return rlsErr
		}
		wrapped := &pgxTx{tx: tx}
		txCtx, hooks := db.ContextWithCommitHooks(db.ContextWithTx(ctx, tx))
		if runErr := fn(txCtx, wrapped); runErr != nil {
			return runErr
		}
		committedHooks = hooks
		return nil
	})
	txDuration.Observe(time.Since(start).Seconds())
	if err != nil {
		txTotal.WithLabelValues("rolled_back").Inc()
		lctx := logging.WithOperation(ctx, "repo", "transaction")
		switch {
		case IsRetryableTxError(err):
			logging.LogInfraWarning(lctx, "repo.tx.retry_exhausted", "postgres.TxManager.execute", "retry_exhausted", err)
		case apperr.IsClientStatus(err) || logging.IsContextCanceled(err):
			// A rejected request (validation, forbidden, conflict, ...) or a
			// client that went away rolls back by design; it is not a DB fault.
		default:
			logging.LogInfraFailure(lctx, "db.tx.manager.failed", "postgres.TxManager.execute", "run", err)
		}
		return fmt.Errorf("transaction failed: %w", err)
	}
	txTotal.WithLabelValues("committed").Inc()
	if committedHooks != nil {
		committedHooks.Run()
	}
	return nil
}

// TxFromContext and ContextWithTx live in db package (db.TxFromContext, db.ContextWithTx).

// Querier returns the pgx.Tx if one is active in context, otherwise the pool.
func Querier(ctx context.Context, pool db.DBTX) db.DBTX {
	if tx := db.TxFromContext(ctx); tx != nil {
		return tx
	}
	return pool
}

// ReadQueryCtx marks ctx for read-replica routing when pool supports it.
func ReadQueryCtx(ctx context.Context, pool db.Pool) context.Context {
	return db.ReadCtxForPool(ctx, pool)
}

// Compile-time check.
var _ db.TxManager = (*TxManager)(nil)
