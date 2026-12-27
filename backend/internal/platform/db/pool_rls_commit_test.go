package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var errCommitLost = errors.New("connection lost at commit")

type oneRow struct {
	pgx.Rows
	read bool
}

func (r *oneRow) Next() bool        { first := !r.read; r.read = true; return first }
func (r *oneRow) Close()            {}
func (r *oneRow) Err() error        { return nil }
func (r *oneRow) Scan(...any) error { return nil }

type lostCommitTx struct{ pgx.Tx }

func (lostCommitTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (lostCommitTx) Query(context.Context, string, ...any) (pgx.Rows, error) { return &oneRow{}, nil }
func (lostCommitTx) QueryRow(context.Context, string, ...any) pgx.Row        { return &oneRow{} }
func (lostCommitTx) Commit(context.Context) error                            { return errCommitLost }
func (lostCommitTx) Rollback(context.Context) error                          { return nil }

type lostCommitPool struct{ Pool }

func (lostCommitPool) Begin(context.Context) (pgx.Tx, error) { return lostCommitTx{}, nil }

// INSERT ... RETURNING whose commit fails wrote nothing: the caller hears it.
func TestRLSPoolReportsAFailedCommitOfAReturningWrite(t *testing.T) {
	p := NewRLSPool(lostCommitPool{})
	if err := p.queryRowViaTx(context.Background(), "INSERT ... RETURNING id").Scan(); !errors.Is(err, errCommitLost) {
		t.Errorf("one row: err = %v", err)
	}
	rows, err := p.queryViaTx(context.Background(), "INSERT ... RETURNING id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if n != 1 || !errors.Is(rows.Err(), errCommitLost) {
		t.Errorf("rows: read %d, err = %v", n, rows.Err())
	}
}
