//go:build integration

package http_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

const tillLines = `[{"product_id":"p1","product_name":"Crate","quantity":2,"unit_price":"50","discount_total":"10","tax_total":"12.6","tax_rate":14,"line_total":"90"}]`

// soldAtTheTill writes what a till does when it sells to a customer on
// account: the sale, its invoice with the till's own lines, and its journal.
func (s *sisterBooks) soldAtTheTill(t *testing.T, number string) string {
	t.Helper()
	b := s.ours
	sale, invoice, register := uuid.NewString(), uuid.NewString(), uuid.NewString()
	b.exec(b.ctx, `INSERT INTO registers (id, tenant_id, company_id, name, status) VALUES ($1, $2, $3, 'Till', 'closed')`, register, b.tenantID, b.companyID)
	b.exec(b.ctx, `INSERT INTO sales (id, tenant_id, company_id, sale_number, customer_id, status, subtotal, tax, total, register_id, sale_date, items) VALUES ($1, $2, $3, $4, $5, 'completed', 90, 12.6, 102.6, $6, '2025-03-01', $7)`,
		sale, b.tenantID, b.companyID, number, s.customer, register, tillLines)
	b.exec(b.ctx, `INSERT INTO invoices (id, tenant_id, company_id, invoice_number, invoice_type, sale_id, customer_id, customer_name, status, payment_status, currency, invoice_date, issued_at,
			subtotal, tax, discount, total, amount_paid, balance_due, items)
		VALUES ($1, $2, $3, $4, 'sales', $5, $6, 'Sister', 'sent', 'unpaid', 'USD', '2025-03-01', '2025-03-01', 90, 12.6, 10, 102.6, 0, 102.6, $7)`,
		invoice, b.tenantID, b.companyID, number, sale, s.customer,
		tillLines)
	posted, err := b.finPort().PostJournalEntry(b.ctx, plugincaps.JournalEntryRequest{
		CompanyID: b.companyID, Date: conv.ToTime("2025-03-01"), Description: "POS sale " + number, DedupeKey: "sale:" + sale,
		ReferenceType: "sale", ReferenceID: sale, ReferenceNumber: number, JournalType: "sale",
		Lines: []plugincaps.JournalLine{{AccountID: "accounts_receivable", Debit: 102.6}, {AccountID: "sales_tax_payable", Credit: 12.6}, {AccountID: "sales_revenue", Credit: 90}},
	})
	require.NoError(t, err)
	require.True(t, posted.Posted, posted.ValidationErrors)
	return invoice
}

func (b *financeBooks) finPort() plugincaps.FinancePostPort {
	port, err := b.deps.Registry.Get(b.ctx, plugincaps.CapFinancePost)
	b.must("finance port", err)
	return port.(plugincaps.FinancePostPort)
}

// What a till sold a sister company on account is billed there for what it came
// to, and taken out of the statements like any other invoice.
func TestIntercompany_ATillSaleOnAccount(t *testing.T) {
	s := newSisterBooks(t, "USD")
	invoice := s.soldAtTheTill(t, "POS-1")
	out := s.ok(t, s.usCtx, "draftSisterBill", map[string]any{"invoice_id": invoice})
	bill := object(out["bill"])
	require.Equal(t, 102.6, bill["total"])
	line := object(conv.ExtractItems(s.theirs.get("Invoice", conv.AsString(bill["id"]))["items"])[0])
	require.Equal(t, []any{2.0, 50.0, 10.0}, []any{line["quantity"], line["unit_price"], line["discount"]})
	_, err := s.theirs.fin.Invoices().Update(s.themCtx, conv.AsString(bill["id"]), map[string]any{"status": "sent"})
	require.NoError(t, err)
	check := func(owed float64) {
		t.Helper()
		report, lines := s.statements(t, "2025-01-01", "2025-12-31")
		require.Empty(t, report["mismatches"])
		require.InDelta(t, -owed, lines["1100"]["elimination"].(float64), 0.001)
		require.InDelta(t, -90, statementFigure(t, report["elimination_profit_loss"], "total_revenue"), 0.001)
	}
	check(102.6)

	// Settled at the counter here, and as a payment of the bill there.
	b := s.ours
	payment := uuid.NewString()
	b.exec(b.ctx, `INSERT INTO payments (id, tenant_id, company_id, payment_type, reference_type, reference_id, customer_id, payment_method, direction, status, currency, exchange_rate, amount, created_at)
		VALUES ($1, $2, $3, 'customer_settlement', 'customer', $4, $4, 'cash', 'in', 'completed', 'USD', 1, 42.6, '2025-03-05')`, payment, b.tenantID, b.companyID, s.customer)
	posted, err := b.finPort().PostJournalEntry(b.ctx, plugincaps.JournalEntryRequest{
		CompanyID: b.companyID, Date: conv.ToTime("2025-03-05"), Description: "Customer account settlement", DedupeKey: "customer-settlement:" + payment,
		ReferenceType: "payment", ReferenceID: payment, JournalType: "payment",
		Lines: []plugincaps.JournalLine{{AccountID: "cash", Debit: 42.6}, {AccountID: "accounts_receivable", Credit: 42.6}},
	})
	require.NoError(t, err)
	require.True(t, posted.Posted, posted.ValidationErrors)
	s.theirs.mustPay(map[string]any{"payment_type": "disbursement", "reference_type": "invoice", "reference_id": bill["id"], "amount": 42.6, "status": "completed", "paid_at": "2025-03-05"})
	check(60)

	// Goods brought back to the till come off both the debt and the sales.
	back := uuid.NewString()
	b.exec(b.ctx, `INSERT INTO returns (id, tenant_id, company_id, return_number, sale_id, status, subtotal, tax, restocking_fee, total, returned_at, return_date, items, customer_id)
		SELECT $1, tenant_id, company_id, 'RET-1', sale_id, 'completed', 20, 2.8, 0, 22.8, '2025-03-06', '2025-03-06', '[{"product_id":"p1","quantity_returned":1}]', customer_id FROM invoices WHERE id = $2`, back, invoice)
	b.exec(b.ctx, `INSERT INTO invoice_allocations (id, tenant_id, company_id, invoice_id, source_type, source_id, amount, allocated_on)
		VALUES (gen_random_uuid()::text, $1, $2, $3, 'return', $4, 22.8, '2025-03-06')`, b.tenantID, b.companyID, invoice, back)
	posted, err = b.finPort().PostJournalEntry(b.ctx, plugincaps.JournalEntryRequest{
		CompanyID: b.companyID, Date: conv.ToTime("2025-03-06"), Description: "POS return", DedupeKey: "return:" + back,
		ReferenceType: "return", ReferenceID: back, JournalType: "return",
		Lines: []plugincaps.JournalLine{{AccountID: "sales_revenue", Debit: 20}, {AccountID: "sales_tax_payable", Debit: 2.8}, {AccountID: "accounts_receivable", Credit: 22.8}},
	})
	require.NoError(t, err)
	require.True(t, posted.Posted, posted.ValidationErrors)
	report, _ := s.statements(t, "2025-01-01", "2025-12-31")
	gaps := map[string]float64{}
	for _, raw := range report["mismatches"].([]any) {
		gaps[object(raw)["kind"].(string)] = object(raw)["difference"].(float64)
	}
	require.Equal(t, map[string]float64{"invoices": -22.8, "sales": -20}, gaps)
}
