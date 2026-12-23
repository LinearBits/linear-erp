package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// IntercompanyLedger sums, per account, what the company's posted lines of the
// window hold about each sister company, over the same lines and dates
// AggregateLedgers sums.
//
// receivable and payable are the lines of the customer and supplier the sister
// company is. sales and purchases are what its invoices and bills put on
// revenue and on costs, before tax. due_from and due_to are what one paid for
// the other. A document's amount is counted once per journal and class, on its
// first line; a line of no document counts in the company's own currency, as do
// those of a till, whose journals name their customer only by the sale's
// invoice, the invoice a return was taken off, or the payment.
func (r *PostgresRepository) IntercompanyLedger(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]types.IntercompanyLedgerRow, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	base, err := r.CompanyBaseCurrency(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	window, args, err := ledgerWindowFilter([]any{tenantID, companyID, base}, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		WITH partner AS (
			SELECT partner_company_id, customer_id, supplier_id FROM intercompany_partners
			WHERE tenant_id = $1::uuid AND company_id = $2
		), role AS (
			-- What a line's account is for: its kind in the chart, or what the
			-- company's default accounts use it as.
			SELECT id AS account_id, lower(btrim(account_subtype)) AS symbol FROM chart_of_accounts WHERE tenant_id = $1::uuid AND company_id = $2
			UNION
			SELECT account_id, symbol FROM posting_accounts WHERE tenant_id = $1::uuid AND company_id = $2
		), till AS (
			SELECT 'sale' AS kind, i.sale_id AS id, i.customer_id FROM invoices i JOIN partner ON partner.customer_id = i.customer_id
			WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.sale_id IS NOT NULL
			UNION
			SELECT 'return', a.source_id, i.customer_id FROM invoices i JOIN partner ON partner.customer_id = i.customer_id
			JOIN invoice_allocations a ON a.tenant_id = i.tenant_id AND a.company_id = i.company_id AND a.invoice_id = i.id AND a.source_type = 'return'
			WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.sale_id IS NOT NULL
			UNION
			SELECT 'payment', p.id, p.customer_id FROM payments p JOIN partner ON partner.customer_id = p.customer_id
			WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.payment_type = 'customer_settlement'
		), control AS (
			SELECT partner.partner_company_id AS partner, CASE WHEN COALESCE(tl.customer_id, till.customer_id) = partner.customer_id THEN 'receivable' ELSE 'payable' END AS class,
				tl.id, tl.journal_id, tl.account_id, tl.debit - tl.credit AS amount, j.journal_type,
				i.currency AS invoice_currency, i.total AS invoice_total,
				j.dedupe_key IN ('invoice:' || i.id, 'invoice_void:' || i.id) AS is_invoice,
				p.currency AS payment_currency, p.amount AS payment_amount
			FROM transaction_ledgers tl`+postedLedgerJoin+`
			LEFT JOIN till ON tl.customer_id IS NULL AND tl.supplier_id IS NULL AND till.kind = lower(j.reference_type) AND till.id = j.reference_id
			JOIN partner ON (COALESCE(tl.customer_id, till.customer_id) = partner.customer_id
					AND EXISTS (SELECT 1 FROM role WHERE role.account_id = tl.account_id AND role.symbol = 'accounts_receivable'))
				OR (tl.supplier_id = partner.supplier_id
					AND EXISTS (SELECT 1 FROM role WHERE role.account_id = tl.account_id AND role.symbol = 'accounts_payable'))
			LEFT JOIN invoices i ON lower(j.reference_type) = 'invoice' AND i.tenant_id = j.tenant_id AND i.company_id = j.company_id AND i.id = j.reference_id
			LEFT JOIN payments p ON lower(j.reference_type) = 'payment' AND p.tenant_id = j.tenant_id AND p.company_id = j.company_id AND p.id = j.reference_id
				-- A deposit settles invoices a part at a time: each journal is its own amount.
				AND COALESCE(j.dedupe_key, '') NOT LIKE 'deposit\_use%'
			WHERE tl.tenant_id = $1::uuid AND tl.company_id = $2 AND tl.deleted_at IS NULL`+window+`
		), trade AS (
			SELECT partner.partner_company_id AS partner, CASE WHEN i.invoice_type IN ('sales', 'credit_note') THEN 'sales' ELSE 'purchases' END AS class,
				tl.id, tl.journal_id, tl.account_id, tl.debit - tl.credit AS amount, i.currency,
				i.total - COALESCE(i.tax, 0) AS net, j.dedupe_key IN ('invoice:' || i.id, 'invoice_void:' || i.id) AS is_invoice
			FROM journals j
			JOIN invoices i ON i.tenant_id = j.tenant_id AND i.company_id = j.company_id AND i.id = j.reference_id AND NOT i.is_opening
			JOIN partner ON (i.invoice_type IN ('sales', 'credit_note') AND i.customer_id = partner.customer_id)
				OR (i.invoice_type IN ('purchase', 'purchase_credit_note') AND i.supplier_id = partner.supplier_id)
			JOIN transaction_ledgers tl ON tl.journal_id = j.id AND tl.tenant_id = j.tenant_id AND tl.deleted_at IS NULL
			JOIN chart_of_accounts ca ON ca.id = tl.account_id AND ca.tenant_id = tl.tenant_id
			WHERE j.tenant_id = $1::uuid AND j.company_id = $2 AND j.deleted_at IS NULL AND lower(j.status) IN ('posted', 'reversed')
				AND lower(j.reference_type) = 'invoice'
				AND CASE WHEN i.invoice_type IN ('sales', 'credit_note')
					THEN lower(ca.account_type) = 'revenue' OR EXISTS (SELECT 1 FROM role WHERE role.account_id = tl.account_id AND role.symbol = 'deferred_revenue')
					ELSE j.dedupe_key IN ('invoice:' || i.id, 'invoice_void:' || i.id)
						AND NOT EXISTS (SELECT 1 FROM role WHERE role.account_id = tl.account_id AND role.symbol IN ('accounts_payable', 'input_tax')) END`+window+`
		), counter AS (
			SELECT partner.partner_company_id AS partner, tl.account_id, tl.debit - tl.credit AS amount
			FROM till
			JOIN partner ON partner.customer_id = till.customer_id
			JOIN journals j ON j.tenant_id = $1::uuid AND j.company_id = $2 AND j.deleted_at IS NULL AND lower(j.status) IN ('posted', 'reversed')
				AND lower(j.reference_type) = till.kind AND j.reference_id = till.id
			JOIN transaction_ledgers tl ON tl.journal_id = j.id AND tl.tenant_id = j.tenant_id AND tl.deleted_at IS NULL
			JOIN chart_of_accounts ca ON ca.id = tl.account_id AND ca.tenant_id = tl.tenant_id AND lower(ca.account_type) = 'revenue'
			WHERE till.kind IN ('sale', 'return')`+window+`
		), due AS (
			SELECT CASE WHEN x.company_id = $2 THEN x.partner_company_id ELSE x.company_id END AS partner,
				CASE WHEN (x.company_id = $2) = (x.kind <> 'repayment') THEN 'due_from' ELSE 'due_to' END AS class,
				tl.account_id, tl.debit - tl.credit AS amount, x.currency, SIGN(tl.debit - tl.credit) * x.amount AS document
			FROM intercompany_payments x
			JOIN journals j ON j.tenant_id = x.tenant_id AND j.company_id = $2 AND j.deleted_at IS NULL AND lower(j.status) IN ('posted', 'reversed')
				AND j.id IN (x.journal_id, x.void_journal_id, x.partner_journal_id, x.partner_void_journal_id)
			JOIN transaction_ledgers tl ON tl.journal_id = j.id AND tl.tenant_id = j.tenant_id AND tl.deleted_at IS NULL
				AND tl.account_id = CASE WHEN x.company_id = $2 THEN x.due_account_id ELSE x.partner_due_account_id END
			WHERE x.tenant_id = $1::uuid AND $2 IN (x.company_id, x.partner_company_id)`+window+`
		), held AS (
			SELECT partner, class, account_id, amount,
				COALESCE(NULLIF(invoice_currency, ''), NULLIF(payment_currency, ''), $3) AS currency,
				CASE
					WHEN is_invoice THEN SIGN(amount) * invoice_total
					WHEN invoice_currency IS NOT NULL THEN 0
					WHEN payment_amount IS NOT NULL THEN CASE WHEN ROW_NUMBER() OVER (PARTITION BY journal_id, class ORDER BY id) = 1
						THEN SIGN(SUM(amount) OVER (PARTITION BY journal_id, class)) * payment_amount ELSE 0 END
					ELSE amount
				END AS document
			FROM control
			UNION ALL
			SELECT partner, class, account_id, amount, COALESCE(NULLIF(currency, ''), $3),
				CASE WHEN is_invoice AND ROW_NUMBER() OVER (PARTITION BY journal_id, class ORDER BY id) = 1
					THEN SIGN(SUM(amount) OVER (PARTITION BY journal_id, class)) * net ELSE 0 END
			FROM trade
			UNION ALL
			SELECT partner, 'sales', account_id, amount, $3, amount FROM counter
			UNION ALL
			SELECT partner, class, account_id, amount, currency, document FROM due
		)
		SELECT held.partner, held.class, upper(held.currency), held.account_id, COALESCE(ca.account_code, ''), COALESCE(ca.account_name, ''),
			lower(COALESCE(ca.account_type, '')), lower(COALESCE(ca.account_subtype, '')),
			SUM(held.amount)::float8, SUM(held.document)::float8
		FROM held LEFT JOIN chart_of_accounts ca ON ca.id = held.account_id AND ca.tenant_id = $1::uuid
		GROUP BY 1, 2, 3, 4, 5, 6, 7, 8
		HAVING SUM(held.amount) <> 0 OR SUM(held.document) <> 0
		ORDER BY 1, 2, 3, 5, 4`, args...)
	if err != nil {
		return nil, fmt.Errorf("read what the books hold about sister companies: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[types.IntercompanyLedgerRow])
}
