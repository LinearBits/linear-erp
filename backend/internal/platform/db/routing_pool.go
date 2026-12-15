package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type readOnlyContextKey struct{}

// WithReadOnly marks the context so ReadWritePool routes queries to the read replica.
func WithReadOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnlyContextKey{}, true)
}

func isReadOnly(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(readOnlyContextKey{}).(bool)
	return v
}

// ReadWritePool routes read-only operations to Read and writes to Write.
// Active transactions always use Write.
type ReadWritePool struct {
	Write Pool
	Read  Pool
}

var _ Pool = (*ReadWritePool)(nil)

// NewReadWritePool returns a pool that sends read-only context operations to read.
// When read is nil, Write is used for all operations.
func NewReadWritePool(write, read Pool) *ReadWritePool {
	if read == nil {
		read = write
	}
	return &ReadWritePool{Write: write, Read: read}
}

func (p *ReadWritePool) poolFor(ctx context.Context) Pool {
	if TxFromContext(ctx) != nil {
		return p.Write
	}
	if isReadOnly(ctx) {
		return p.Read
	}
	return p.Write
}

func (p *ReadWritePool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.poolFor(ctx).Query(ctx, sql, args...)
}

func (p *ReadWritePool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.poolFor(ctx).QueryRow(ctx, sql, args...)
}

func (p *ReadWritePool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.poolFor(ctx).Exec(ctx, sql, args...)
}

func (p *ReadWritePool) Begin(ctx context.Context) (pgx.Tx, error) {
	return p.Write.Begin(ctx)
}

func (p *ReadWritePool) BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error) {
	return p.Write.BeginTx(ctx, txOptions)
}

// ReadCtxForPool marks ctx read-only when pool is a ReadWritePool with a distinct read target.
// Active transactions are left unchanged so writes inside a tx stay on the primary.
func ReadCtxForPool(ctx context.Context, pool Pool) context.Context {
	if TxFromContext(ctx) != nil {
		return ctx
	}
	rw, ok := pool.(*ReadWritePool)
	if !ok || rw.Read == rw.Write {
		return ctx
	}
	return WithReadOnly(ctx)
}
