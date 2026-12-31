package online

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type posStubPool struct {
	execFn     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	queryFn    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
}

func (p *posStubPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.execFn(ctx, sql, args...)
}
func (p *posStubPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.queryFn(ctx, sql, args...)
}
func (p *posStubPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.queryRowFn(ctx, sql, args...)
}
func (p *posStubPool) Begin(context.Context) (pgx.Tx, error)                  { return nil, pgx.ErrTxClosed }
func (p *posStubPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, pgx.ErrTxClosed }

type posStubRow struct{ fn func(dest ...any) error }

func (r posStubRow) Scan(dest ...any) error { return r.fn(dest...) }

func TestReturnRefundPaymentsPaginatesPast50(t *testing.T) {
	t.Parallel()
	mock := testutil.NewMockEntityRepository()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})

	for i := 1; i <= 55; i++ {
		retID := fmt.Sprintf("ret-%d", i)
		mock.Seed("Payment", map[string]any{
			"id":             fmt.Sprintf("pay-%02d", i),
			"tenant_id":      "t1",
			"company_id":     "c1",
			"reference_type": "sale",
			"reference_id":   "sale-1",
			"payment_method": plugincaps.PrepaidOrderTender,
			"status":         "pending",
			"raw_payload":    map[string]any{"return_id": retID},
		})
	}
	s := &Service{deps: depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(mock),
	})}
	rows, err := s.returnRefundPayments(ctx, onlinepay.RefundJob{
		SaleID:   "sale-1",
		ReturnID: "ret-55",
	}, map[string]any{"status": "pending"})
	if err != nil {
		t.Fatalf("returnRefundPayments: %v", err)
	}
	if len(rows) != 1 || rows[0]["id"] != "pay-55" {
		t.Fatalf("expected pay-55 past offset 50, got %+v", rows)
	}
}

func TestClaimOrderReturnRefundIsIdempotent(t *testing.T) {
	t.Parallel()
	scope := tenant.Scope{TenantID: "t1", CompanyID: "c1"}
	seen := map[string]bool{}
	var gotArgs []any
	q := &posStubPool{
		execFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
			if !strings.Contains(sql, "online_payment_events") || !strings.Contains(sql, "ON CONFLICT") {
				t.Fatalf("unexpected SQL: %s", sql)
			}
			gotArgs = args
			key := args[2].(string)
			if seen[key] {
				return pgconn.NewCommandTag("INSERT 0 0"), nil
			}
			seen[key] = true
			return pgconn.NewCommandTag("INSERT 0 1"), nil
		},
	}
	job := onlinepay.RefundJob{ID: "job-42", RefundKey: "rk-42"}
	fresh, err := claimOrderReturnRefund(context.Background(), q, scope, job)
	if err != nil || !fresh || gotArgs[2] != "job-42" {
		t.Fatalf("first claim got (%v, %v, key=%v), want (true, nil, job-42)", fresh, err, gotArgs[2])
	}
	again, err := claimOrderReturnRefund(context.Background(), q, scope, job)
	if err != nil || again {
		t.Fatalf("second claim got (%v, %v), want (false, nil)", again, err)
	}
}

func TestFlagReviewRefundFailedReopensRefundDueForSettledOrders(t *testing.T) {
	t.Parallel()
	var capturedSQL string
	pool := &posStubPool{
		execFn: func(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
			capturedSQL = sql
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	s := &Service{deps: depstest.Complete(pluginkit.ServiceDeps{DB: pool})}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	p := orderPayments{s: s}
	if err := p.flag(ctx, onlinepay.Attempt{
		ReferenceID:  "ord-1",
		ReviewReason: onlinepay.ReviewRefundFailed,
		ReviewNote:   "card expired",
	}); err != nil {
		t.Fatalf("flag: %v", err)
	}
	if !strings.Contains(capturedSQL, "GREATEST(refund_due_amount, paid_amount - refunded_amount - sale_paid_amount)") ||
		!strings.Contains(capturedSQL, "status IN ('declined', 'cancelled', 'completed')") {
		t.Fatalf("expected guarded refund_due_amount restore SQL, got: %s", capturedSQL)
	}
}

func TestSaleVoidedClearsRefundDueWhenNoActiveRefundOwnsIt(t *testing.T) {
	t.Parallel()
	var updateSQL string
	pool := &posStubPool{
		queryRowFn: func(_ context.Context, _ string, _ ...any) pgx.Row {
			return posStubRow{fn: func(dest ...any) error {
				*dest[0].(*string) = "ord-1"
				*dest[1].(*string) = "WEB-001"
				*dest[2].(*string) = statusCompleted
				*dest[3].(*float64) = 0
				return nil
			}}
		},
		execFn: func(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
			if strings.Contains(sql, "UPDATE online_orders") {
				updateSQL = sql
			}
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
		queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
			return nil, pgx.ErrNoRows
		},
	}
	s := &Service{deps: depstest.Complete(pluginkit.ServiceDeps{DB: pool})}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	// publish() queries the order after UPDATE; stop after capturing the SQL.
	_ = s.SaleVoided(ctx, "sale-1")
	if updateSQL == "" {
		t.Fatal("expected UPDATE online_orders to execute")
	}
	for _, want := range []string{
		"refund_due_amount = CASE",
		"online_payment_refund_jobs",
		"online_payment_refunds",
		"ELSE 0",
		"refund_problem = CASE",
	} {
		if !strings.Contains(updateSQL, want) {
			t.Fatalf("expected SaleVoided SQL to contain %q, got: %s", want, updateSQL)
		}
	}
}

var _ = decimal.Zero
var _ db.DBTX = (*posStubPool)(nil)
