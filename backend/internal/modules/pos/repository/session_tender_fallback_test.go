package repository

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func dec(v string) *decimal.Decimal {
	d := decimal.RequireFromString(v)
	return &d
}

// sessionFixture is one open session's sales and what finance recorded for
// them: a legacy cash sale without payments, a payment-backed cash sale, a
// split sale without payments, a legacy card sale, a sale whose only payment
// is pending and one whose only payment was deleted.
func sessionFixture() ([]sessionSale, map[string]plugincaps.SalePaymentSummary) {
	sales := []sessionSale{
		{ID: "legacy-cash", SessionID: "sess-1", Total: dec("10"), Method: "cash", HasMethod: true, CashMethod: true},
		{ID: "payment-backed", SessionID: "sess-1", Total: dec("10"), Method: "cash", HasMethod: true, CashMethod: true},
		{ID: "ambiguous-split", SessionID: "sess-1", Total: dec("9"), Method: "split", HasMethod: true},
		{ID: "legacy-card", SessionID: "sess-1", Total: dec("5"), Method: "card", HasMethod: true},
		{ID: "pending-payment", SessionID: "sess-1", Total: dec("7"), Method: "cash", HasMethod: true, CashMethod: true},
		{ID: "deleted-payment", SessionID: "sess-1", Total: dec("4"), Method: "cash", HasMethod: true, CashMethod: true},
	}
	payments := map[string]plugincaps.SalePaymentSummary{
		"payment-backed": {Recorded: 1, CashIn: decimal.RequireFromString("8"),
			TendersIn: map[string]decimal.Decimal{"cash": decimal.RequireFromString("8")}},
		"pending-payment": {Recorded: 1, TendersIn: map[string]decimal.Decimal{}},
	}
	return sales, payments
}

// Completed sale payments are authoritative; a sale falls back to its own
// method and total only when finance recorded no sale payment for it.
func TestSessionTotalsFallBackOnlyWithoutSalePayments(t *testing.T) {
	sales, payments := sessionFixture()
	if cash := sessionCashSales(sales, payments); !cash["sess-1"].Equal(decimal.RequireFromString("22")) || len(cash) != 1 {
		t.Fatalf("cash = %v, want 22 for sess-1", cash)
	}
	tenders := sessionTenders(sales, payments)
	got := map[string]string{}
	for m, v := range tenders {
		got[m] = v.String()
	}
	if want := map[string]string{"cash": "22", "card": "5", "split": "9"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("tenders = %v, want %v", got, want)
	}
	// Without finance every sale stands for its own tenders.
	if cash := sessionCashSales(sales, nil); !cash["sess-1"].Equal(decimal.RequireFromString("31")) {
		t.Fatalf("cash without finance = %v, want 31", cash)
	}
}

type fakeSalePayments struct {
	plugincaps.FinanceDocumentsPort
	asked    []string
	payments map[string]plugincaps.SalePaymentSummary
}

func (f *fakeSalePayments) SalePaymentSummaries(_ context.Context, _, _ string, saleIDs []string) (map[string]plugincaps.SalePaymentSummary, error) {
	f.asked = append(f.asked, saleIDs...)
	return f.payments, nil
}

func TestSalePaymentSummaries_FromFinanceOrNone(t *testing.T) {
	sales, payments := sessionFixture()
	ctx := context.Background()
	finance := &fakeSalePayments{payments: payments}
	repo := NewRepository(nil).WithSalePayments(func(context.Context) (plugincaps.FinanceDocumentsPort, error) { return finance, nil })
	got, err := repo.salePaymentSummaries(ctx, "t1", "c1", sales)
	if err != nil || !reflect.DeepEqual(got, payments) {
		t.Fatalf("summaries = %v, %v", got, err)
	}
	if len(finance.asked) != len(sales) {
		t.Fatalf("finance asked about %v", finance.asked)
	}
	unavailable := NewRepository(nil).WithSalePayments(func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
		return nil, plugincaps.ErrCapabilityUnavailable
	})
	if got, err := unavailable.salePaymentSummaries(ctx, "t1", "c1", sales); err != nil || got != nil {
		t.Fatalf("finance unavailable = %v, %v; want none", got, err)
	}
	failing := NewRepository(nil).WithSalePayments(func(context.Context) (plugincaps.FinanceDocumentsPort, error) {
		return nil, errors.New("boom")
	})
	if _, err := failing.salePaymentSummaries(ctx, "t1", "c1", sales); err == nil {
		t.Fatal("a resolve failure must surface")
	}
	if got, err := NewRepository(nil).salePaymentSummaries(ctx, "t1", "c1", sales); err != nil || got != nil {
		t.Fatalf("unwired = %v, %v; want none", got, err)
	}
}

// The eligible sales of a session on Postgres: once the session is closed,
// business dates (sale_date, else created_at) up to closed_at decide.
func TestEligibleSessionSalesFollowBusinessDates(t *testing.T) {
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
	for _, sql := range []string{
		`CREATE TEMP TABLE cashier_sessions (id text, tenant_id text, company_id text, status text, closed_at timestamptz) ON COMMIT DROP`,
		`CREATE TEMP TABLE sales (id text, tenant_id text, company_id text, session_id text, deleted_at timestamptz, status text, total numeric, created_at timestamptz, payment_method text, sale_date timestamptz) ON COMMIT DROP`,
		`INSERT INTO cashier_sessions VALUES ('sess-1','tenant-1','company-1','open',NULL)`,
		`INSERT INTO sales VALUES
		 ('legacy-cash','tenant-1','company-1','sess-1',NULL,'completed',10,now(),' Cash ',NULL),
		 ('card','tenant-1','company-1','sess-1',NULL,'completed',5,now(),'card',NULL),
		 ('blank','tenant-1','company-1','sess-1',NULL,'completed',3,now(),'  ',NULL),
		 ('refund','tenant-1','company-1','sess-1',NULL,'completed',-2,now(),'cash',NULL),
		 ('voided','tenant-1','company-1','sess-1',NULL,'voided',6,now(),'cash',NULL)`,
	} {
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewRepository(nil)
	txCtx := db.ContextWithTx(ctx, tx)
	eligible := func() []string {
		t.Helper()
		sales, err := repo.eligibleSessionSales(txCtx, "tenant-1", "company-1", []string{"sess-1"})
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, s := range sales {
			ids = append(ids, s.ID)
			if s.ID == "legacy-cash" && (!s.CashMethod || !s.HasMethod || s.Method != " Cash ") {
				t.Fatalf("legacy cash sale = %+v", s)
			}
			if s.ID == "blank" && s.HasMethod {
				t.Fatalf("a blank method is no method: %+v", s)
			}
		}
		sort.Strings(ids)
		return ids
	}
	if got := eligible(); !reflect.DeepEqual(got, []string{"blank", "card", "legacy-cash"}) {
		t.Fatalf("open session sales = %v", got)
	}
	for _, sql := range []string{
		`UPDATE cashier_sessions SET status='closed', closed_at=now() WHERE id='sess-1'`,
		`UPDATE sales SET created_at=now()+interval '1 minute', sale_date=now()-interval '1 minute' WHERE id='legacy-cash'`,
		`INSERT INTO sales VALUES ('postclose-dated','tenant-1','company-1','sess-1',NULL,'completed',5,now()-interval '1 minute','cash',now()+interval '1 minute')`,
	} {
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if got := eligible(); !reflect.DeepEqual(got, []string{"blank", "card", "legacy-cash"}) {
		t.Fatalf("closed session sales = %v; want business dates to control the close", got)
	}
}
