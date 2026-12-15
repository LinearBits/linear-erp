package repository

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var _ types.POSRepository = (*PostgresRepository)(nil)

func TestSignedCashMovementRejectsUnknownType(t *testing.T) {
	if _, err := signedCashMovement("future_type", 10); err == nil {
		t.Fatal("unknown cash movement type was ignored")
	}
	if got, err := signedCashMovement(types.CashMovementRefund, 10); err != nil || got != -10 {
		t.Fatalf("known cash refund = %v, err = %v", got, err)
	}
}

type missingSessionRegisterPool struct {
	db.Pool
	calls int
}

func (p *missingSessionRegisterPool) Exec(_ context.Context, query string, _ ...any) (pgconn.CommandTag, error) {
	p.calls++
	if strings.Contains(query, "UPDATE cashier_sessions") {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	if strings.Contains(query, "UPDATE registers") {
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}
	panic("unexpected query")
}

type missingSessionRegisterTx struct {
	pgx.Tx
	pool *missingSessionRegisterPool
}

func (tx missingSessionRegisterTx) Exec(ctx context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	return tx.pool.Exec(ctx, query, args...)
}

func TestSessionCashMutationRejectsMissingRegister(t *testing.T) {
	pool := &missingSessionRegisterPool{}
	ctx := db.ContextWithTx(tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"}), missingSessionRegisterTx{pool: pool})
	repo := NewRepository(pool)
	for name, run := range map[string]func() error{
		"sale": func() error {
			return repo.IncrementSessionTotals(ctx, "t1", "c1", "sess-1", 10, 1, 10, 0, 0)
		},
		"void": func() error {
			return repo.AdjustSessionTotalsForVoid(ctx, "t1", "c1", "sess-1", 10, -10, 0, 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := run(); !apperr.IsConflict(err) {
				t.Fatalf("cash posted without a register = %v, want conflict", err)
			}
		})
	}
}

func TestSessionCashMutationRequiresTransactionBeforeWriting(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for name, run := range map[string]func(*PostgresRepository) error{
		"sale": func(repo *PostgresRepository) error {
			return repo.IncrementSessionTotals(ctx, "t1", "c1", "sess-1", 10, 1, 10, 0, 0)
		},
		"void": func(repo *PostgresRepository) error {
			return repo.AdjustSessionTotalsForVoid(ctx, "t1", "c1", "sess-1", 10, -10, 0, 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			pool := &missingSessionRegisterPool{}
			if err := run(NewRepository(pool)); err == nil || pool.calls != 0 {
				t.Fatalf("cash mutation without a transaction = %v, %d writes; want error before writing", err, pool.calls)
			}
		})
	}
}

func TestSessionCashMutationPostgres(t *testing.T) {
	url := os.Getenv("POS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("POS_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, ddl := range []string{
		`CREATE TEMP TABLE cashier_sessions (
			id text PRIMARY KEY, tenant_id text, company_id text, register_id text,
			status text, deleted_at timestamptz, updated_at timestamptz,
			total_sales numeric, total_transactions integer, total_cash numeric,
			total_card numeric, total_mobile numeric
		) ON COMMIT DROP`,
		`CREATE TEMP TABLE registers (
			id text PRIMARY KEY, tenant_id text, company_id text, status text,
			deleted_at timestamptz, updated_at timestamptz, current_balance numeric
		) ON COMMIT DROP`,
	} {
		if _, err := tx.Exec(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO cashier_sessions (id, tenant_id, company_id, register_id, status)
		VALUES ('sess-1', 't1', 'c1', 'reg-1', 'open')`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, status, current_balance)
		VALUES ('reg-1', 't1', 'c1', 'open', 0)`); err != nil {
		t.Fatal(err)
	}
	txCtx := db.ContextWithTx(tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1"}), tx)
	repo := NewRepository(pool)
	if err := repo.IncrementSessionTotals(txCtx, "t1", "c1", "sess-1", 10, 1, 10, 0, 0); err != nil {
		t.Fatalf("cash sale on open register: %v", err)
	}
	var balance float64
	if err := tx.QueryRow(ctx, `SELECT current_balance FROM registers WHERE id = 'reg-1'`).Scan(&balance); err != nil || balance != 10 {
		t.Fatalf("register balance after sale = %v, %v", balance, err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT before_void_replay`); err != nil {
		t.Fatal(err)
	}
	if err := repo.AdjustSessionTotalsForVoid(txCtx, "t1", "c1", "sess-1", 10, -10, 0, 0); err != nil {
		t.Fatalf("first void: %v", err)
	}
	if err := repo.AdjustSessionTotalsForVoid(txCtx, "t1", "c1", "sess-1", 10, -10, 0, 0); !apperr.IsConflict(err) {
		t.Fatalf("repeated void = %v, want conflict", err)
	}
	var sales float64
	var transactions int
	if err := tx.QueryRow(ctx, `SELECT total_sales, total_transactions FROM cashier_sessions WHERE id = 'sess-1'`).Scan(&sales, &transactions); err != nil || sales != 0 || transactions != 0 {
		t.Fatalf("session after repeated void = %v sales, %v transactions, %v", sales, transactions, err)
	}
	if err := tx.QueryRow(ctx, `SELECT current_balance FROM registers WHERE id = 'reg-1'`).Scan(&balance); err != nil || balance != 0 {
		t.Fatalf("register balance after repeated void = %v, %v", balance, err)
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_void_replay`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT before_tender_mismatch`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE cashier_sessions SET total_cash = 0, total_card = 10 WHERE id = 'sess-1'`); err != nil {
		t.Fatal(err)
	}
	if err := repo.AdjustSessionTotalsForVoid(txCtx, "t1", "c1", "sess-1", 10, -10, 0, 0); !apperr.IsConflict(err) {
		t.Fatalf("void with insufficient cash tender = %v, want conflict", err)
	}
	if err := tx.QueryRow(ctx, `SELECT total_sales FROM cashier_sessions WHERE id = 'sess-1'`).Scan(&sales); err != nil || sales != 10 {
		t.Fatalf("session sales after mismatched tender = %v, %v", sales, err)
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_tender_mismatch`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE registers SET status = 'closed' WHERE id = 'reg-1'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT before_void`); err != nil {
		t.Fatal(err)
	}
	if err := repo.AdjustSessionTotalsForVoid(txCtx, "t1", "c1", "sess-1", 10, -10, 0, 0); !apperr.IsConflict(err) {
		t.Fatalf("cash void on closed register = %v, want conflict", err)
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_void`); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT total_sales FROM cashier_sessions WHERE id = 'sess-1'`).Scan(&sales); err != nil || sales != 10 {
		t.Fatalf("session sales after rollback = %v, %v", sales, err)
	}
}
