package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type recordingPool struct {
	name    string
	lastCtx context.Context
	called  bool
}

func (p *recordingPool) Query(ctx context.Context, _ string, _ ...any) (pgx.Rows, error) {
	p.lastCtx = ctx
	p.called = true
	return nil, nil
}

func (p *recordingPool) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	p.lastCtx = ctx
	p.called = true
	return nil
}

func (p *recordingPool) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	p.lastCtx = ctx
	p.called = true
	return pgconn.NewCommandTag(""), nil
}

func (p *recordingPool) Begin(_ context.Context) (pgx.Tx, error) {
	return nil, nil
}

func (p *recordingPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

func TestReadCtxForPool_MarksReadOnlyOnDistinctReplica(t *testing.T) {
	primary := &recordingPool{name: "primary"}
	replica := &recordingPool{name: "replica"}
	rw := NewReadWritePool(primary, replica)

	readCtx := ReadCtxForPool(context.Background(), rw)
	require.True(t, isReadOnly(readCtx))

	rows, _ := rw.Query(readCtx, "SELECT 1")
	if rows != nil {
		rows.Close()
	}
	require.True(t, replica.called)
	require.True(t, isReadOnly(replica.lastCtx))
	require.False(t, primary.called)
}

func TestReadCtxForPool_PrimaryWhenNotMarked(t *testing.T) {
	primary := &recordingPool{name: "primary"}
	replica := &recordingPool{name: "replica"}
	rw := NewReadWritePool(primary, replica)

	rows, _ := rw.Query(context.Background(), "SELECT 1")
	if rows != nil {
		rows.Close()
	}
	require.True(t, primary.called)
	require.False(t, replica.called)
}

func TestReadCtxForPool_SamePoolNoOp(t *testing.T) {
	primary := &recordingPool{name: "primary"}
	rw := NewReadWritePool(primary, primary)
	readCtx := ReadCtxForPool(context.Background(), rw)
	require.False(t, isReadOnly(readCtx))
}
