package db

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// savepointTx records the statements a savepoint sends; failOn fails the one
// that starts with it.
type savepointTx struct {
	pgx.Tx
	sent   []string
	failOn string
}

func (tx *savepointTx) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	tx.sent = append(tx.sent, sql[:strings.LastIndex(sql, " ")])
	if tx.failOn != "" && strings.HasPrefix(sql, tx.failOn) {
		return pgconn.CommandTag{}, errors.New("connection lost")
	}
	return pgconn.CommandTag{}, nil
}

func TestWithSavepoint(t *testing.T) {
	failed := errors.New("the step failed")
	for _, c := range []struct {
		name   string
		failOn string
		step   error
		want   []string
		err    string
	}{
		{name: "a step that works is kept", want: []string{"SAVEPOINT", "RELEASE SAVEPOINT"}},
		{name: "a step that fails is undone alone", step: failed, want: []string{"SAVEPOINT", "ROLLBACK TO SAVEPOINT"}, err: "the step failed"},
		{name: "no savepoint, no step", failOn: "SAVEPOINT", want: []string{"SAVEPOINT"}, err: "begin savepoint"},
		{
			name: "a step that hid its error is undone when it cannot be kept", failOn: "RELEASE",
			want: []string{"SAVEPOINT", "RELEASE SAVEPOINT", "ROLLBACK TO SAVEPOINT"}, err: "release savepoint",
		},
		{name: "a failed undo is reported with its cause", failOn: "ROLLBACK", step: failed, want: []string{"SAVEPOINT", "ROLLBACK TO SAVEPOINT"}, err: "rollback savepoint"},
	} {
		tx := &savepointTx{failOn: c.failOn}
		ran := false
		err := WithSavepoint(ContextWithTx(context.Background(), tx), func(context.Context) error {
			ran = true
			return c.step
		})
		if strings.Join(tx.sent, "; ") != strings.Join(c.want, "; ") {
			t.Errorf("%s: sent %v, want %v", c.name, tx.sent, c.want)
		}
		if (c.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: error %v, want %q", c.name, err, c.err)
		}
		if c.step != nil && !errors.Is(err, c.step) {
			t.Errorf("%s: error %v lost the step's own", c.name, err)
		}
		if ran == (c.failOn == "SAVEPOINT") {
			t.Errorf("%s: step ran = %v", c.name, ran)
		}
	}

	// Outside a transaction there is nothing to undo: the step just runs.
	if err := WithSavepoint(context.Background(), func(context.Context) error { return failed }); !errors.Is(err, failed) {
		t.Fatalf("without a transaction: %v", err)
	}
}
