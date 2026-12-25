//go:build integration

package http_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"
)

// Orders from before finance kept their payment status get the one finance
// would give them.
func TestOldOrdersGetThePaymentStatusFinanceKeeps(t *testing.T) {
	// Consolidated from 20261223920100_erp_sales_order_payment_status.sql
	upgrade := `UPDATE sales_orders o
SET payment_status = CASE
        WHEN o.status = 'invoiced' AND i.issued > 0 AND i.due < 0.00005 THEN 'paid'
        WHEN o.total > 0 AND i.paid >= o.total - 0.00005 THEN 'paid'
        WHEN i.paid > 0 THEN 'partially_paid'
        ELSE 'unpaid' END
FROM (
    SELECT s.id, COUNT(i.id) AS issued, COALESCE(SUM(i.amount_paid), 0) AS paid, COALESCE(SUM(i.balance_due), 0) AS due
    FROM sales_orders s
    LEFT JOIN invoices i
      ON i.tenant_id = s.tenant_id AND i.company_id = s.company_id AND i.sales_order_id = s.id
     AND i.deleted_at IS NULL AND i.status IN ('sent', 'partially_paid', 'paid', 'overdue')
     AND COALESCE(i.invoice_type, 'sales') = 'sales'
    WHERE s.payment_status IS NULL
    GROUP BY s.id
) i
WHERE i.id = o.id AND o.payment_status IS NULL;`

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
