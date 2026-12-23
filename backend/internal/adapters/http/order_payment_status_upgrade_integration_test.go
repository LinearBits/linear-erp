//go:build integration

package http_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/testutil/schemasql"
)

// Orders from before finance kept their payment status get the one finance
// would give them.
func TestOldOrdersGetThePaymentStatusFinanceKeeps(t *testing.T) {
	fill, err := filepath.Glob(filepath.Join(schemasql.MigrationsDir(), "*_erp_sales_order_payment_status.sql"))
	require.NoError(t, err)
	require.Len(t, fill, 1)
	upgrade, err := os.ReadFile(fill[0])
	require.NoError(t, err)

	f := newDepositFixture(t, "Upgrade")
	crate := f.product("crate", 3, 400, nil)
	pay := func(invoice any, amount float64) {
		_, err := f.finance.Payments().Create(f.scope, m{
			"payment_type": "receipt", "customer_id": f.customer, "reference_type": "invoice", "reference_id": invoice, "status": "completed",
			"amount": amount, "payment_method": "bank_transfer", "direction": "in",
		})
		f.must("pay", err)
	}
	want := map[string]string{}
	for name, tc := range map[string]struct {
		billed      bool
		paid, total float64
		status      string
	}{
		"not billed":             {total: 100, status: "unpaid"},
		"billed":                 {billed: true, total: 100, status: "unpaid"},
		"billed and part paid":   {billed: true, paid: 40, total: 100, status: "partially_paid"},
		"billed and paid":        {billed: true, paid: 100, total: 100, status: "paid"},
		"billed for less, paid":  {billed: true, paid: 100, total: 100.05, status: "paid"},
		"billed for less, owing": {billed: true, paid: 60, total: 100.05, status: "partially_paid"},
	} {
		order := f.order(true, nil, orderLine(crate, 10, 10))
		if tc.billed {
			invoice := f.run(name, "invoiceSalesOrder", m{"sales_order_id": order})["invoice_id"]
			f.exec(`UPDATE sales_orders SET total = $2 WHERE id = $1`, order, tc.total)
			if tc.paid > 0 {
				pay(invoice, tc.paid)
			}
		}
		require.Equal(t, tc.status, f.row("SalesOrder", order)["payment_status"], "%s: what finance keeps", name)
		want[order] = tc.status
	}

	tx, err := f.db.(interface {
		Begin(ctx context.Context) (pgx.Tx, error)
	}).Begin(f.ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(f.ctx) }()
	_, err = tx.Exec(f.ctx, `UPDATE sales_orders SET payment_status = NULL WHERE tenant_id = $1`, f.tenantID)
	require.NoError(t, err)
	_, err = tx.Exec(f.ctx, string(upgrade))
	require.NoError(t, err)
	got := map[string]string{}
	for order := range want {
		var status string
		require.NoError(t, tx.QueryRow(f.ctx, `SELECT COALESCE(payment_status, '') FROM sales_orders WHERE id = $1`, order).Scan(&status))
		got[order] = status
	}
	require.Equal(t, want, got)
}
