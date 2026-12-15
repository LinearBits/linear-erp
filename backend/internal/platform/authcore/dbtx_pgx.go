package authcore

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// PoolDBTX adapts a db.Pool to DBTX. Give it the RLS-wrapped app pool so each
// query runs under the tenant scope on its context.
type PoolDBTX struct {
	Pool db.Pool
}

// NewPoolDBTX creates a DBTX over pool.
func NewPoolDBTX(pool db.Pool) DBTX {
	return &PoolDBTX{Pool: pool}
}

func (p *PoolDBTX) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	rows, err := p.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return &pgxRowsAdapter{rows: rows}, nil
}

// pgxRowsAdapter wraps pgx.Rows to satisfy the Rows interface
// (pgx.Rows.Close() has no error return; our interface expects error).
type pgxRowsAdapter struct {
	rows pgx.Rows
}

func (a *pgxRowsAdapter) Next() bool             { return a.rows.Next() }
func (a *pgxRowsAdapter) Scan(dest ...any) error { return a.rows.Scan(dest...) }
func (a *pgxRowsAdapter) Close() error           { a.rows.Close(); return nil }
func (a *pgxRowsAdapter) Err() error             { return a.rows.Err() }
