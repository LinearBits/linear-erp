package service

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// testTxManager runs each transaction with a stand-in pgx.Tx in the context,
// so the service's advisory locks have a transaction to join; the in-memory
// repositories ignore it.
type testTxManager struct{}

type testTx struct{ pgx.Tx }

func (testTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("SELECT 1"), nil
}

// testRoleAssignments are the (user id, role) rows a role lookup in a test
// transaction returns (approvalchain's company role assignments).
var testRoleAssignments [][2]string

// Query answers approvalchain's role-assignment lookups: the last argument is
// the user filtered on.
func (testTx) Query(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
	var rows [][2]string
	user := ""
	if len(args) > 2 {
		user, _ = args[len(args)-1].(string)
	}
	for _, r := range testRoleAssignments {
		if user == "" || r[0] == user {
			rows = append(rows, r)
		}
	}
	return &testRows{rows: rows, i: -1}, nil
}

type testRows struct {
	pgx.Rows
	rows [][2]string
	i    int
}

func (r *testRows) Next() bool { r.i++; return r.i < len(r.rows) }
func (r *testRows) Scan(dest ...any) error {
	*(dest[0].(*string)), *(dest[1].(*string)) = r.rows[r.i][0], r.rows[r.i][1]
	return nil
}
func (r *testRows) Close()     {}
func (r *testRows) Err() error { return nil }

func (testTx) Commit(context.Context) error   { return nil }
func (testTx) Rollback(context.Context) error { return nil }

func (testTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	if tx := db.TxFromContext(ctx); tx != nil {
		return fn(ctx, tx)
	}
	tx := testTx{}
	return fn(db.ContextWithTx(ctx, tx), tx)
}

func (m testTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

func TestLockKey_RequiresATransaction(t *testing.T) {
	if err := lockKey(context.Background(), "k"); err == nil {
		t.Fatal("lock taken outside a transaction")
	}
	err := testTxManager{}.WithTx(context.Background(), func(ctx context.Context, _ db.Tx) error {
		return lockKey(ctx, "k")
	})
	if err != nil {
		t.Fatal(err)
	}
}
