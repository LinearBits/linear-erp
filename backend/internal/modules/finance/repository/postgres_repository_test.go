package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var _ FinanceRepository = (*PostgresRepository)(nil)

func TestAggregateLedgersRejectsInvalidBoundsBeforeQuery(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	for _, tc := range []struct{ from, to string }{
		{from: "2026-03-01garbage"},
		{to: "2026-02-30"},
		{from: "2026-03-02", to: "2026-03-01"},
	} {
		pool := &bankRangeQueryPool{}
		_, err := NewRepository(pool).AggregateLedgers(ctx, "t1", "c1", tc.from, tc.to)
		if apperr.ToCode(err) != apperr.CodeValidation || pool.query != "" {
			t.Fatalf("bounds %q..%q: error=%v query=%q", tc.from, tc.to, err, pool.query)
		}
	}
	day, err := dateOnlyBound("2026-03-01T23:00:00-02:00")
	if err != nil || day != "2026-03-01" {
		t.Fatalf("valid RFC3339 bound: day=%q err=%v", day, err)
	}
}

type bankRangeQueryPool struct {
	db.Pool
	query string
	args  []any
}

func (p *bankRangeQueryPool) Query(_ context.Context, query string, args ...any) (pgx.Rows, error) {
	p.query, p.args = query, args
	return nil, errors.New("captured query")
}

func TestBankLedgerLinesIncludesEntireFinalDate(t *testing.T) {
	pool := &bankRangeQueryPool{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	from := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	err := NewRepository(pool).WalkBankReview(ctx, "t1", "c1", types.BankReviewQuery{
		BankReconciliationRequest: types.BankReconciliationRequest{AccountID: "bank"},
		FromDate:                  from, ToDate: to,
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "captured query") {
		t.Fatalf("expected query failure, got %v", err)
	}
	if !strings.Contains(pool.query, "j.journal_date >= $4 AND j.journal_date < $5") {
		t.Fatalf("ledger date range must be half-open: %q", pool.query)
	}
	if len(pool.args) != 12 || pool.args[3] != from || pool.args[4] != to.AddDate(0, 0, 1) {
		t.Fatalf("final day excluded: args=%v", pool.args)
	}
}

type bankInsertPool struct {
	db.Pool
	calls     int
	batchSize []int
	queries   []string
	args      [][]any
}

func (p *bankInsertPool) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	p.calls++
	p.queries = append(p.queries, query)
	p.args = append(p.args, append([]any(nil), args...))
	rows := (len(args) - 2) / 7
	p.batchSize = append(p.batchSize, rows)
	if p.calls == 1 {
		rows--
	}
	return pgconn.NewCommandTag(fmt.Sprintf("INSERT 0 %d", rows)), nil
}

func TestInsertBankStatementLinesBatchesAndCountsConflicts(t *testing.T) {
	pool := &bankInsertPool{}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	lines := make([]types.BankStatementLine, 1100)
	for i := range lines {
		lines[i] = types.BankStatementLine{AccountID: "bank", StatementDate: time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC),
			Description: fmt.Sprintf("description-%d", i), Reference: "reference", Amount: 10,
			LineHash: fmt.Sprintf("line-%d", i), CreatedBy: "user"}
	}
	added, err := NewRepository(pool).InsertBankStatementLines(ctx, "t1", "c1", lines)
	if err != nil || added != len(lines)-1 || pool.calls != 3 {
		t.Fatalf("added=%d calls=%d err=%v", added, pool.calls, err)
	}
	for batch, size := range []int{500, 500, 100} {
		if pool.batchSize[batch] != size {
			t.Fatalf("batch %d has %d rows, want %d", batch, pool.batchSize[batch], size)
		}
		query, args := pool.queries[batch], pool.args[batch]
		if !strings.Contains(query, "ON CONFLICT (tenant_id, company_id, account_id, line_hash) DO NOTHING") {
			t.Fatalf("batch lost idempotency guard: %q", query)
		}
		if !strings.Contains(query, fmt.Sprintf("NULLIF($%d, '')", len(args))) {
			t.Fatalf("batch %d has incorrect final placeholder", batch)
		}
		first := batch * 500
		last := first + size - 1
		if len(args) != 2+7*size || args[0] != "t1" || args[1] != "c1" ||
			args[2] != "bank" || args[4] != lines[first].Description || args[5] != "reference" ||
			args[7] != lines[first].LineHash || args[len(args)-2] != lines[last].LineHash || args[len(args)-1] != "user" {
			t.Fatalf("batch %d has incorrect arguments", batch)
		}
	}
}
