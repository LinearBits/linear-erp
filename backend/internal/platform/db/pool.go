package db

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
)

// DBTX is the interface for query/exec operations (implemented by *pgxpool.Pool and pgx.Tx).
type DBTX interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Pool is the interface for a database pool (DBTX + Begin). Used by repositories and TxManager.
type Pool interface {
	DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

// Ensure *pgxpool.Pool implements Pool.
var _ Pool = (*pgxpool.Pool)(nil)

// PoolWithCircuitBreaker wraps a pgx pool so each call runs through a circuit breaker.
type PoolWithCircuitBreaker struct {
	Pool *pgxpool.Pool
	CB   *resilience.CircuitBreaker
	// DefaultIsoLevel, when set, applies to every transaction begun without an
	// explicit level: a pool shared with a host that defaults to READ COMMITTED
	// still runs ERP transactions at the level ERP is designed for.
	DefaultIsoLevel pgx.TxIsoLevel
}

// Ensure PoolWithCircuitBreaker implements Pool.
var _ Pool = (*PoolWithCircuitBreaker)(nil)

// Unwrap returns the underlying *pgxpool.Pool so callers that need direct pool
// access (e.g. migration runners) can retrieve it via a duck-type assertion.
func (w *PoolWithCircuitBreaker) Unwrap() *pgxpool.Pool { return w.Pool }

func logPoolCBFailure(ctx context.Context, event, step string, err error) {
	if err == nil {
		return
	}
	level := slog.LevelError
	if logging.IsContextCanceled(err) {
		level = slog.LevelInfo
	}
	logging.InfraEvent(
		ctx, level, event,
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "db.PoolWithCircuitBreaker"),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
	)
}

// isClientSQLError returns true when Postgres answered cleanly and rejected a
// query/statement solely due to missing rows (pgx.ErrNoRows), caller/data
// constraints (SQLSTATE class 22 data exceptions, class 23 integrity
// constraint violations, P0001 raised by a trigger), a statement it would not
// run (class 42) or a concurrent writer (40001: statements run at repeatable
// read). Those are caller/application errors rather than database outages, so
// they must not trip the circuit breaker.
func isClientSQLError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && len(pgErr.Code) >= 2 {
		switch pgErr.Code[:2] {
		case "22", "23", "42":
			return true
		}
		return pgErr.Code == "40001" || pgErr.Code == "P0001"
	}
	return false
}

// Query runs the query through the circuit breaker.
func (w *PoolWithCircuitBreaker) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	var rows pgx.Rows
	var opErr error
	cbErr := w.CB.Execute(ctx, func(ctx context.Context) error {
		var e error
		//nolint:sqlclosecheck // caller closes returned pgx.Rows.
		rows, e = w.Pool.Query(ctx, sql, args...)
		if isClientSQLError(e) {
			opErr = e
			return nil
		}
		return e
	})
	if cbErr != nil {
		logPoolCBFailure(ctx, "db.pool.circuit_breaker.query_failed", "query", cbErr)
		return nil, cbErr
	}
	if opErr != nil {
		return nil, opErr
	}
	return rows, nil
}

// errRow implements pgx.Row and returns the given error from Scan so callers
// get the circuit breaker error instead of a misleading Scan failure.
type errRow struct{ err error }

func (e errRow) Scan(...any) error { return e.err }

// cbRow wraps pgx.Rows for QueryRow after Query has already executed inside
// Execute(), forwarding any unexpected row-iteration/decode error (except client
// SQL errors and ErrNoRows) to the circuit breaker.
type cbRow struct {
	rows pgx.Rows
	cb   *resilience.CircuitBreaker
	err  error
	done bool
}

func (r *cbRow) Scan(dest ...any) error {
	if r.done {
		return r.err
	}
	r.done = true
	if r.rows == nil {
		r.err = pgx.ErrNoRows
		return r.err
	}
	defer r.rows.Close()
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			if !isClientSQLError(err) && r.cb != nil {
				r.cb.RecordFailure(err)
			}
			r.err = err
			return err
		}
		r.err = pgx.ErrNoRows
		return r.err
	}
	err := r.rows.Scan(dest...)
	r.rows.Close()
	if err == nil {
		err = r.rows.Err()
	}
	if err != nil && !isClientSQLError(err) && r.cb != nil {
		r.cb.RecordFailure(err)
	}
	r.err = err
	return err
}

// QueryRow runs the query through the circuit breaker. Executing Query() inside
// CB.Execute ensures half-open probes actually hit PostgreSQL before closing
// the breaker, while client SQL errors (SQLSTATE 22*/23*) never trip it.
func (w *PoolWithCircuitBreaker) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	var rows pgx.Rows
	var opErr error
	cbErr := w.CB.Execute(ctx, func(ctx context.Context) error {
		var e error
		//nolint:sqlclosecheck // caller closes returned pgx.Rows.
		rows, e = w.Pool.Query(ctx, sql, args...)
		if isClientSQLError(e) {
			opErr = e
			return nil
		}
		return e
	})
	if cbErr != nil {
		logPoolCBFailure(ctx, "db.pool.circuit_breaker.query_row_failed", "query_row", cbErr)
		return errRow{err: cbErr}
	}
	if opErr != nil {
		return errRow{err: opErr}
	}
	return &cbRow{rows: rows, cb: w.CB}
}

// Exec runs the exec through the circuit breaker.
func (w *PoolWithCircuitBreaker) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	var tag pgconn.CommandTag
	var opErr error
	cbErr := w.CB.Execute(ctx, func(ctx context.Context) error {
		var e error
		tag, e = w.Pool.Exec(ctx, sql, args...)
		if isClientSQLError(e) {
			opErr = e
			return nil
		}
		return e
	})
	if cbErr != nil {
		logPoolCBFailure(ctx, "db.pool.circuit_breaker.exec_failed", "exec", cbErr)
		return tag, cbErr
	}
	if opErr != nil {
		return tag, opErr
	}
	return tag, nil
}

// Begin starts a transaction through the circuit breaker.
func (w *PoolWithCircuitBreaker) Begin(ctx context.Context) (pgx.Tx, error) {
	if w.DefaultIsoLevel != "" {
		return w.BeginTx(ctx, pgx.TxOptions{})
	}
	var tx pgx.Tx
	err := w.CB.Execute(ctx, func(ctx context.Context) error {
		var e error
		tx, e = w.Pool.Begin(ctx)
		return e
	})
	if err != nil {
		logPoolCBFailure(ctx, "db.pool.circuit_breaker.begin_failed", "begin", err)
	}
	return tx, err
}

// BeginTx starts a transaction with explicit options through the circuit breaker.
func (w *PoolWithCircuitBreaker) BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error) {
	if txOptions.IsoLevel == "" {
		txOptions.IsoLevel = w.DefaultIsoLevel
	}
	var tx pgx.Tx
	err := w.CB.Execute(ctx, func(ctx context.Context) error {
		var e error
		tx, e = w.Pool.BeginTx(ctx, txOptions)
		return e
	})
	if err != nil {
		logPoolCBFailure(ctx, "db.pool.circuit_breaker.begin_tx_failed", "begin_tx", err)
	}
	return tx, err
}

// AcquireWithTimeout acquires a connection from the pool with an explicit timeout.
// This ensures that slow Postgres servers cannot cause handler goroutines to block indefinitely.
// K1 hardening: connection acquire timeout missing — all Acquire calls must use timeout.
func (w *PoolWithCircuitBreaker) AcquireWithTimeout(ctx context.Context, timeout time.Duration) (*pgxpool.Conn, error) {
	if timeout <= 0 {
		return nil, fmt.Errorf("acquire timeout must be positive")
	}
	acqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var conn *pgxpool.Conn
	err := w.CB.Execute(acqCtx, func(ctx context.Context) error {
		var e error
		conn, e = w.Pool.Acquire(ctx)
		return e
	})
	if err != nil {
		logPoolCBFailure(acqCtx, "db.pool.circuit_breaker.acquire_failed", "acquire", err)
	}
	return conn, err
}

// NewPoolWithCircuitBreaker returns a Pool that wraps the given pool with the circuit breaker.
func NewPoolWithCircuitBreaker(pool *pgxpool.Pool, cb *resilience.CircuitBreaker) *PoolWithCircuitBreaker {
	return &PoolWithCircuitBreaker{Pool: pool, CB: cb}
}

// UnwrapPgxPool returns the underlying *pgxpool.Pool from a possibly wrapped Pool
// (RLSPool, PoolWithCircuitBreaker). Used by background jobs that need a pinned
// connection for session-level advisory locks. Returns nil if the chain cannot be
// resolved to a *pgxpool.Pool.
func UnwrapPgxPool(p Pool) *pgxpool.Pool {
	for p != nil {
		switch v := p.(type) {
		case *pgxpool.Pool:
			return v
		case *PoolWithCircuitBreaker:
			if v == nil {
				return nil
			}
			p = v.Pool
		case *RLSPool:
			if v == nil {
				return nil
			}
			p = v.inner
		default:
			return nil
		}
	}
	return nil
}
