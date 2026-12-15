package repository

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
)

// callerTxQueries records the statement issued through a caller's transaction.
type callerTxQueries struct {
	pgx.Tx
	sql  string
	args []any
}

func (tx *callerTxQueries) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	tx.sql, tx.args = sql, args
	return processRunRow{err: pgx.ErrNoRows}
}

// A decision recorded in another module's transaction is delivered to the run
// through that transaction, and only to a run of the caller's tenant and
// company: the lock that guards the signal must read through the caller's
// transaction and be scoped, or the decision could commit without the signal
// or reach a run of another company.
func TestGetLogicProcessRunForUpdate_LocksThroughTheCallersTransactionInItsScope(t *testing.T) {
	tx := &callerTxQueries{}
	ctx := db.ContextWithTx(processRunScope(), tx)

	// The pool refuses QueryRow: the read must not leave the transaction.
	_, err := NewLogicStore(&processRunPool{}).GetLogicProcessRunForUpdate(ctx, "run-1")
	if !errors.Is(err, NotFound()) {
		t.Fatalf("a run outside the scope: err=%v, want not found", err)
	}
	if !reflect.DeepEqual(tx.args, []any{"run-1", "tenant-1", "company-1"}) {
		t.Fatalf("lock args = %v, want the run id with the caller's tenant and company", tx.args)
	}
	for _, clause := range []string{"WHERE id = $1 AND tenant_id = $2 AND company_id = $3", "FOR UPDATE"} {
		if !strings.Contains(tx.sql, clause) {
			t.Fatalf("lock statement lacks %q:\n%s", clause, tx.sql)
		}
	}
}
