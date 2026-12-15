package db

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func logRLSFailure(ctx context.Context, event, step string, err error) {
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
		slog.String(logging.FieldFailureLocation, "db.RLSPool"),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(logging.ClassifyDBError(err))),
	)
}

// resetRLS clears the tenant RLS GUCs before a pooled connection is released.
// It runs on a non-cancellable context: if the request ctx is already Done, a
// plain reset would no-op and the connection would return to the pool still
// carrying app.tenant_id, leaking that tenant's scope into the next borrower.
// If the reset itself fails, the connection is destroyed so it can never be
// reused with stale session state.
func resetRLS(ctx context.Context, conn *pgxpool.Conn) {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := tenant.ResetRLSSessionConn(rctx, conn); err != nil {
		logRLSFailure(ctx, "db.rls.reset_failed", "reset_session", err)
		conn.Conn().Close(rctx)
	}
}

// ErrNoBypassPool reports cross-tenant work (tenant.NeedsBypass) on an RLSPool
// built without a bypass pool. Nothing reaches the tenant pool instead: its role
// is subject to row-level security and no session setting lifts that.
var ErrNoBypassPool = errors.New("db: cross-tenant scope but no RLS bypass pool is configured (RLS_BYPASS_DATABASE_URL)")

// RLSPool wraps a Pool so autocommit operations run with tenant RLS GUCs set.
// When a pgx.Tx is already in context, operations delegate to that transaction.
// Autocommit paths use session-level GUCs on an acquired connection (PERF) instead
// of wrapping every query in BEGIN/COMMIT. Scopes that read across tenants
// (tenant.NeedsBypass) run on the bypass pool, whose role has BYPASSRLS.
type RLSPool struct {
	inner  Pool
	pgx    *pgxpool.Pool
	bypass Pool
}

var _ Pool = (*RLSPool)(nil)

// RLSPoolOption configures NewRLSPool.
type RLSPoolOption func(*RLSPool)

// WithBypassPool sends cross-tenant scopes to bypass, a pool whose role
// bypasses row-level security. Without it such scopes fail with ErrNoBypassPool.
func WithBypassPool(bypass Pool) RLSPoolOption {
	return func(p *RLSPool) { p.bypass = bypass }
}

// NewRLSPool returns a Pool that applies tenant RLS session config on autocommit paths.
func NewRLSPool(inner Pool, opts ...RLSPoolOption) *RLSPool {
	if inner == nil {
		return nil
	}
	p := &RLSPool{inner: inner, pgx: UnwrapPgxPool(inner)}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// HasBypassPool reports whether cross-tenant scopes have a pool to run on.
func (p *RLSPool) HasBypassPool() bool { return p != nil && p.bypass != nil }

// bypassPool returns the pool for a cross-tenant scope, or ErrNoBypassPool.
func (p *RLSPool) bypassPool(ctx context.Context, step string) (Pool, error) {
	if p.bypass == nil {
		logRLSFailure(ctx, "db.rls.no_bypass_pool", step, ErrNoBypassPool)
		return nil, ErrNoBypassPool
	}
	return p.bypass, nil
}

func (p *RLSPool) circuitBreaker() *resilience.CircuitBreaker {
	cur := p.inner
	for cur != nil {
		switch v := cur.(type) {
		case *PoolWithCircuitBreaker:
			if v == nil {
				return nil
			}
			return v.CB
		case *RLSPool:
			if v == nil {
				return nil
			}
			cur = v.inner
		default:
			return nil
		}
	}
	return nil
}

func (p *RLSPool) executeCB(ctx context.Context, fn func(context.Context) error) error {
	cb := p.circuitBreaker()
	if cb == nil {
		return fn(ctx)
	}
	var opErr error
	cbErr := cb.Execute(ctx, func(callCtx context.Context) error {
		err := fn(callCtx)
		if isClientSQLError(err) {
			opErr = err
			return nil
		}
		return err
	})
	if cbErr != nil {
		return cbErr
	}
	return opErr
}

func (p *RLSPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if tx := TxFromContext(ctx); tx != nil {
		return tx.Query(ctx, sql, args...)
	}
	if tenant.NeedsBypass(ctx) {
		bp, err := p.bypassPool(ctx, "query_bypass")
		if err != nil {
			return nil, err
		}
		return bp.Query(ctx, sql, args...)
	}
	if p.pgx == nil {
		return p.queryViaTx(ctx, sql, args...)
	}
	var conn *pgxpool.Conn
	var rows pgx.Rows
	err := p.executeCB(ctx, func(callCtx context.Context) error {
		c, err := p.pgx.Acquire(callCtx)
		if err != nil {
			logRLSFailure(callCtx, "db.rls.acquire_failed", "query_acquire", err)
			return err
		}
		if err := tenant.ApplyRLSSessionConn(callCtx, c); err != nil {
			logRLSFailure(callCtx, "db.rls.apply_failed", "query_apply", err)
			resetRLS(callCtx, c)
			c.Release()
			return err
		}
		r, err := c.Query(callCtx, sql, args...)
		if err != nil {
			resetRLS(callCtx, c)
			c.Release()
			return err
		}
		conn = c
		rows = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &rlsConnRows{Rows: rows, conn: conn, ctx: ctx}, nil
}

func (p *RLSPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if tx := TxFromContext(ctx); tx != nil {
		return tx.QueryRow(ctx, sql, args...)
	}
	if tenant.NeedsBypass(ctx) {
		bp, err := p.bypassPool(ctx, "queryrow_bypass")
		if err != nil {
			return errRow{err: err}
		}
		return bp.QueryRow(ctx, sql, args...)
	}
	if p.pgx == nil {
		return p.queryRowViaTx(ctx, sql, args...)
	}
	var conn *pgxpool.Conn
	var rows pgx.Rows
	err := p.executeCB(ctx, func(callCtx context.Context) error {
		c, err := p.pgx.Acquire(callCtx)
		if err != nil {
			logRLSFailure(callCtx, "db.rls.acquire_failed", "query_row_acquire", err)
			return err
		}
		if err := tenant.ApplyRLSSessionConn(callCtx, c); err != nil {
			logRLSFailure(callCtx, "db.rls.apply_failed", "query_row_apply", err)
			resetRLS(callCtx, c)
			c.Release()
			return err
		}
		r, err := c.Query(callCtx, sql, args...)
		if err != nil {
			resetRLS(callCtx, c)
			c.Release()
			return err
		}
		conn = c
		rows = r
		return nil
	})
	if err != nil {
		return errRow{err: err}
	}
	return &rlsConnRow{rows: rows, conn: conn, ctx: ctx, cb: p.circuitBreaker()}
}

func (p *RLSPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if tx := TxFromContext(ctx); tx != nil {
		return tx.Exec(ctx, sql, args...)
	}
	if tenant.NeedsBypass(ctx) {
		bp, err := p.bypassPool(ctx, "exec_bypass")
		if err != nil {
			return pgconn.CommandTag{}, err
		}
		return bp.Exec(ctx, sql, args...)
	}
	if p.pgx == nil {
		return p.execViaTx(ctx, sql, args...)
	}
	var tag pgconn.CommandTag
	err := p.executeCB(ctx, func(callCtx context.Context) error {
		c, err := p.pgx.Acquire(callCtx)
		if err != nil {
			logRLSFailure(callCtx, "db.rls.acquire_failed", "exec_acquire", err)
			return err
		}
		defer c.Release()
		defer resetRLS(callCtx, c)
		if err := tenant.ApplyRLSSessionConn(callCtx, c); err != nil {
			logRLSFailure(callCtx, "db.rls.apply_failed", "exec_apply", err)
			return err
		}
		var execErr error
		tag, execErr = c.Exec(callCtx, sql, args...)
		return execErr
	})
	return tag, err
}

func (p *RLSPool) Begin(ctx context.Context) (pgx.Tx, error) {
	return p.BeginTx(ctx, pgx.TxOptions{})
}

func (p *RLSPool) BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error) {
	if tx := TxFromContext(ctx); tx != nil {
		return nil, errors.New("rls pool: cannot begin nested transaction without savepoints")
	}
	begin := p.inner
	if tenant.NeedsBypass(ctx) {
		bp, err := p.bypassPool(ctx, "begin_tx_bypass")
		if err != nil {
			return nil, err
		}
		begin = bp
	}
	tx, err := begin.BeginTx(ctx, txOptions)
	if err != nil {
		logRLSFailure(ctx, "db.rls.begin_failed", "begin_tx", err)
		return nil, err
	}
	if err := tenant.ApplyRLSSession(ctx, tx); err != nil {
		logRLSFailure(ctx, "db.rls.apply_failed", "begin_tx_apply", err)
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

type rlsConnRows struct {
	pgx.Rows
	conn *pgxpool.Conn
	ctx  context.Context
}

func (r *rlsConnRows) Close() {
	if r.Rows != nil {
		r.Rows.Close()
	}
	if r.conn != nil {
		resetRLS(r.ctx, r.conn)
		r.conn.Release()
		r.conn = nil
	}
}

type rlsConnRow struct {
	rows    pgx.Rows
	conn    *pgxpool.Conn
	ctx     context.Context
	cb      *resilience.CircuitBreaker
	scanErr error
	done    bool
}

func (r *rlsConnRow) Scan(dest ...any) error {
	if r.done {
		return r.scanErr
	}
	r.done = true
	defer func() {
		if r.rows != nil {
			r.rows.Close()
		}
		if r.conn != nil {
			resetRLS(r.ctx, r.conn)
			r.conn.Release()
			r.conn = nil
		}
	}()
	if r.rows == nil {
		r.scanErr = pgx.ErrNoRows
		return r.scanErr
	}
	if !r.rows.Next() {
		if err := r.rows.Err(); err != nil {
			if !isClientSQLError(err) && r.cb != nil {
				r.cb.RecordFailure(err)
			}
			r.scanErr = err
			return err
		}
		r.scanErr = pgx.ErrNoRows
		return r.scanErr
	}
	err := r.rows.Scan(dest...)
	r.rows.Close()
	if err == nil {
		err = r.rows.Err()
	}
	if err != nil && !isClientSQLError(err) && r.cb != nil {
		r.cb.RecordFailure(err)
	}
	r.scanErr = err
	return err
}

func (p *RLSPool) queryViaTx(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	tx, err := p.inner.Begin(ctx)
	if err != nil {
		logRLSFailure(ctx, "db.rls.begin_failed", "query_via_tx_begin", err)
		return nil, err
	}
	if err := tenant.ApplyRLSSession(ctx, tx); err != nil {
		logRLSFailure(ctx, "db.rls.apply_failed", "query_via_tx_apply", err)
		_ = tx.Rollback(ctx)
		return nil, err
	}
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return &rlsRows{Rows: rows, tx: tx, ctx: ctx}, nil
}

func (p *RLSPool) queryRowViaTx(ctx context.Context, sql string, args ...any) pgx.Row {
	tx, err := p.inner.Begin(ctx)
	if err != nil {
		logRLSFailure(ctx, "db.rls.begin_failed", "query_row_via_tx_begin", err)
		return errRow{err: err}
	}
	if err := tenant.ApplyRLSSession(ctx, tx); err != nil {
		logRLSFailure(ctx, "db.rls.apply_failed", "query_row_via_tx_apply", err)
		_ = tx.Rollback(ctx)
		return errRow{err: err}
	}
	return &rlsRow{Row: tx.QueryRow(ctx, sql, args...), tx: tx, ctx: ctx}
}

func (p *RLSPool) execViaTx(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	tx, err := p.inner.Begin(ctx)
	if err != nil {
		logRLSFailure(ctx, "db.rls.begin_failed", "exec_via_tx_begin", err)
		return pgconn.CommandTag{}, err
	}
	if err := tenant.ApplyRLSSession(ctx, tx); err != nil {
		logRLSFailure(ctx, "db.rls.apply_failed", "exec_via_tx_apply", err)
		_ = tx.Rollback(ctx)
		return pgconn.CommandTag{}, err
	}
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		_ = tx.Rollback(ctx)
		return tag, err
	}
	if err := tx.Commit(ctx); err != nil {
		logRLSFailure(ctx, "db.rls.commit_failed", "exec_via_tx_commit", err)
		return tag, err
	}
	return tag, nil
}

type rlsRows struct {
	pgx.Rows
	tx  pgx.Tx
	ctx context.Context
}

func (r *rlsRows) Close() {
	if r.Rows != nil {
		r.Rows.Close()
	}
	if r.tx != nil {
		_ = r.tx.Commit(r.ctx)
		r.tx = nil
	}
}

type rlsRow struct {
	pgx.Row
	tx      pgx.Tx
	ctx     context.Context
	scanErr error
	done    bool
}

func (r *rlsRow) Scan(dest ...any) error {
	if r.done {
		return r.scanErr
	}
	r.scanErr = r.Row.Scan(dest...)
	r.done = true
	if r.tx != nil {
		if r.scanErr != nil && !errors.Is(r.scanErr, pgx.ErrNoRows) {
			_ = r.tx.Rollback(r.ctx)
		} else {
			_ = r.tx.Commit(r.ctx)
		}
		r.tx = nil
	}
	return r.scanErr
}
