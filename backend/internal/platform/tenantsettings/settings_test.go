package tenantsettings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// gatePool answers the approval gate read with one row or one error.
type gatePool struct {
	enabled bool
	err     error
}

func (p gatePool) Scan(dest ...any) error {
	if p.err != nil {
		return p.err
	}
	*(dest[0].(*bool)) = p.enabled
	return nil
}

func (p gatePool) QueryRow(context.Context, string, ...any) pgx.Row { return p }
func (p gatePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (p gatePool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected exec")
}
func (p gatePool) Begin(context.Context) (pgx.Tx, error) { return nil, pgx.ErrTxClosed }
func (p gatePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, pgx.ErrTxClosed
}

// A failed read used to answer "gate off", so a publish during a database
// hiccup skipped the tenant's second approver.
func TestIsApprovalGateEnabled_ReportsAFailedRead(t *testing.T) {
	ctx := context.Background()
	if on, err := IsApprovalGateEnabled(ctx, gatePool{enabled: true}, "t1"); !on || err != nil {
		t.Fatalf("enabled row: on=%v err=%v, want on", on, err)
	}
	if on, err := IsApprovalGateEnabled(ctx, gatePool{err: pgx.ErrNoRows}, "t1"); on || err != nil {
		t.Fatalf("no settings row: on=%v err=%v, want off without an error", on, err)
	}
	failed := errors.New("acquire: timeout")
	if on, err := IsApprovalGateEnabled(ctx, gatePool{err: failed}, "t1"); on || !errors.Is(err, failed) {
		t.Fatalf("failed read: on=%v err=%v, want the error", on, err)
	}
}

// writePool records the statement and arguments of one write.
type writePool struct {
	gatePool
	sql  string
	args []any
}

func (p *writePool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.sql, p.args = sql, args
	return pgconn.CommandTag{}, nil
}

func TestSetApprovalGateEnabled_UpsertsTheTenantRow(t *testing.T) {
	pool := &writePool{}
	if err := SetApprovalGateEnabled(context.Background(), pool, "t1", true); err != nil {
		t.Fatalf("SetApprovalGateEnabled: %v", err)
	}
	// A tenant without a settings row gets one: the read treats a missing row as "off".
	if !strings.Contains(pool.sql, "ON CONFLICT (tenant_id) DO UPDATE") || len(pool.args) != 2 ||
		pool.args[0] != "t1" || pool.args[1] != true {
		t.Fatalf("write = %q %v, want an upsert of the tenant's gate", pool.sql, pool.args)
	}
	if err := SetApprovalGateEnabled(context.Background(), pool, "", true); err == nil {
		t.Fatal("a write without a tenant went through")
	}
}
