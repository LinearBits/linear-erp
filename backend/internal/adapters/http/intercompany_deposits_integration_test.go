//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// A deposit pays a sister company's invoices in parts: each part settles its
// own amount, not the whole deposit again.
func TestIntercompany_ADepositSettlesByItsParts(t *testing.T) {
	s := newSisterBooks(t, "USD")
	b := s.ours
	deposits := b.fin.(plugincaps.OrderDepositsPort)
	order := uuid.NewString()
	b.exec(b.ctx, `INSERT INTO sales_orders (id, tenant_id, company_id, order_number, customer_id, customer_name, status, total) VALUES ($1, $2, $3, 'SO-1', $4, 'Sister', 'confirmed', 114)`,
		order, b.tenantID, b.companyID, s.customer)
	_, err := deposits.HoldDeposit(b.ctx, plugincaps.HoldDepositRequest{
		For: plugincaps.DepositOwner{Type: plugincaps.DepositForSalesOrder, ID: order, Number: "SO-1"}, CustomerID: s.customer,
		Amount: 100, PaymentMethod: "bank_transfer", PaidOn: "2025-01-31", DocumentTotal: 114, IdempotencyKey: uuid.NewString(),
	})
	require.NoError(t, err)
	var owed float64
	var bills []string
	for _, net := range []float64{60, 40} {
		invoice := b.issue("2025-02-01", net, map[string]any{"customer_id": s.customer})
		b.exec(b.ctx, `UPDATE invoices SET sales_order_id = $2 WHERE id = $1`, invoice, order)
		require.NoError(t, deposits.ApplyToOpenInvoices(b.ctx, order))
		owed += conv.ToFloat64(b.get("Invoice", invoice)["balance_due"])
		bill := object(s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice})["bill"])["id"]
		_, err = s.theirs.fin.Invoices().Update(s.themCtx, conv.AsString(bill), map[string]any{"status": "sent"})
		require.NoError(t, err)
		bills = append(bills, conv.AsString(bill))
	}
	require.InDelta(t, 14, owed, 0.001)

	for i, amount := range []float64{68.4, 31.6} {
		s.theirs.mustPay(map[string]any{"payment_type": "disbursement", "reference_type": "invoice", "reference_id": bills[i], "amount": amount, "status": "completed", "paid_at": "2025-02-02"})
	}

	report, lines := s.statements(t, "2025-01-01", "2099-12-31")
	require.Empty(t, report["mismatches"])
	require.InDelta(t, -14, lines["1100"]["elimination"].(float64), 0.001)
	require.InDelta(t, 14, lines["2000"]["elimination"].(float64), 0.001)
}
