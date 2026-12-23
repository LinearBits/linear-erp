package repository

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// CreateInvoiceAllocation records that a payment, credit note or return
// settles part of an invoice or bill.
func (r *PostgresRepository) CreateInvoiceAllocation(ctx context.Context, a *financetypes.InvoiceAllocation) error {
	if err := r.ResolveScope(ctx, &a.TenantID, &a.CompanyID); err != nil {
		return err
	}
	return r.Querier(ctx).QueryRow(ctx, `
		INSERT INTO invoice_allocations (tenant_id, company_id, invoice_id, source_type, source_id, amount, allocated_on, created_by, idempotency_key)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''))
		RETURNING id`,
		a.TenantID, a.CompanyID, a.InvoiceID, a.SourceType, a.SourceID,
		postgres.NumericFromFloat64(a.Amount), a.AllocatedOn, a.CreatedBy, a.IdempotencyKey).Scan(&a.ID)
}

// VoidInvoiceAllocations voids the live allocations of a source and returns
// them.
func (r *PostgresRepository) VoidInvoiceAllocations(ctx context.Context, tenantID, companyID, sourceType, sourceID string) ([]financetypes.InvoiceAllocation, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return r.scanAllocations(ctx, `
		UPDATE invoice_allocations SET voided_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND source_type = $3 AND source_id = $4 AND voided_at IS NULL
		RETURNING id, invoice_id, source_type, source_id, amount::float8, allocated_on, COALESCE(idempotency_key, '')`,
		tenantID, companyID, sourceType, sourceID)
}

// InvoiceAllocationsFrom returns the live allocations of a source.
func (r *PostgresRepository) InvoiceAllocationsFrom(ctx context.Context, tenantID, companyID, sourceType, sourceID string) ([]financetypes.InvoiceAllocation, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return r.scanAllocations(ctx, `
		SELECT id, invoice_id, source_type, source_id, amount::float8, allocated_on, COALESCE(idempotency_key, '') FROM invoice_allocations
		WHERE tenant_id = $1::uuid AND company_id = $2 AND source_type = $3 AND source_id = $4 AND voided_at IS NULL
		ORDER BY allocated_on, created_at`,
		tenantID, companyID, sourceType, sourceID)
}

func (r *PostgresRepository) scanAllocations(ctx context.Context, sql string, args ...any) ([]financetypes.InvoiceAllocation, error) {
	rows, err := r.Querier(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.InvoiceAllocation
	for rows.Next() {
		var a financetypes.InvoiceAllocation
		var on time.Time
		if err := rows.Scan(&a.ID, &a.InvoiceID, &a.SourceType, &a.SourceID, &a.Amount, &on, &a.IdempotencyKey); err != nil {
			return nil, err
		}
		a.AllocatedOn = on
		out = append(out, a)
	}
	return out, rows.Err()
}

// ReceivableBalance is what a customer owes (party_open_balance).
func (r *PostgresRepository) ReceivableBalance(ctx context.Context, tenantID, companyID, customerID string) (float64, error) {
	return r.partyBalance(ctx, tenantID, companyID, financetypes.SideReceivable, customerID)
}

// PayableBalance is what the company owes a supplier (party_open_balance).
func (r *PostgresRepository) PayableBalance(ctx context.Context, tenantID, companyID, supplierID string) (float64, error) {
	return r.partyBalance(ctx, tenantID, companyID, financetypes.SidePayable, supplierID)
}

func (r *PostgresRepository) partyBalance(ctx context.Context, tenantID, companyID, side, partyID string) (float64, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	var v float64
	err := r.Querier(ctx).QueryRow(ctx, `SELECT party_open_balance($1::uuid, $2, $3, $4)::float8`, tenantID, companyID, side, partyID).Scan(&v)
	return v, err
}

// ControlAccountBalanceAsOf is the ledger balance (debits less credits) of an
// account from journals dated up to asOf.
func (r *PostgresRepository) ControlAccountBalanceAsOf(ctx context.Context, tenantID, companyID, accountID string, asOf time.Time) (float64, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	var v float64
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8
		FROM transaction_ledgers l
		JOIN journals j ON j.id = l.journal_id AND j.deleted_at IS NULL AND lower(j.status) IN ('posted', 'reversed')
		WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.account_id = $3 AND l.deleted_at IS NULL
		  AND j.journal_date <= $4::date`,
		tenantID, companyID, accountID, asOf.Format(time.DateOnly)).Scan(&v)
	return v, err
}

// ControlAccountRevaluationAsOf is the part of an account's ledger balance
// (debits less credits, journals dated up to asOf) that foreign-currency
// revaluation journals put there: the unrealized exchange difference, which
// no open item carries. Only the revaluation's own postings count (its
// reference type is the server's); a manual journal can carry any type.
func (r *PostgresRepository) ControlAccountRevaluationAsOf(ctx context.Context, tenantID, companyID, accountID string, asOf time.Time) (float64, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	var v float64
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8
		FROM transaction_ledgers l
		JOIN journals j ON j.id = l.journal_id AND j.deleted_at IS NULL AND lower(j.status) IN ('posted', 'reversed')
		WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.account_id = $3 AND l.deleted_at IS NULL
		  AND j.journal_type = 'fx_revaluation' AND j.reference_type = 'fx-revaluation'
		  AND j.journal_date <= $4::date`,
		tenantID, companyID, accountID, asOf.Format(time.DateOnly)).Scan(&v)
	return v, err
}

// BilledOnAccount is what a bill and the credit notes against it put on an
// account (debits less credits), less what cancelling them took off.
func (r *PostgresRepository) BilledOnAccount(ctx context.Context, tenantID, companyID, accountID, billID string) (float64, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	var v float64
	err := r.Querier(ctx).QueryRow(ctx, `
		WITH billed AS (
			SELECT id FROM invoices
			WHERE tenant_id = $1::uuid AND company_id = $2 AND (id = $4 OR credited_invoice_id = $4)
		)
		SELECT COALESCE(SUM(l.debit - l.credit), 0)::float8
		FROM billed d
		JOIN journals j ON j.tenant_id = $1::uuid AND j.company_id = $2
		  AND j.dedupe_key IN ('invoice:' || d.id, 'invoice_void:' || d.id)
		  AND j.deleted_at IS NULL AND lower(j.status) IN ('posted', 'reversed')
		JOIN transaction_ledgers l ON l.journal_id = j.id AND l.tenant_id = $1::uuid AND l.company_id = $2
		  AND l.account_id = $3 AND l.deleted_at IS NULL`,
		tenantID, companyID, accountID, billID).Scan(&v)
	return v, err
}

// A cancellation has an effective history only when the invoice was issued
// and reversed. Drafts cancelled without a journal have no balance history.
const invoiceReversalHistoryJoin = `
	LEFT JOIN journals reversal ON reversal.tenant_id = i.tenant_id AND reversal.company_id = i.company_id
	  AND reversal.dedupe_key = 'invoice_void:' || i.id AND reversal.status = 'posted'
	  AND reversal.deleted_at IS NULL AND i.status IN ('cancelled', 'canceled', 'voided', 'void')`

// openItemsSQL lists a side's open items as of a moment ($6, the end of the
// day $7): issued invoices and credit notes and the unapplied part of
// payments, each at what was open then. A document issued later, or voided by
// then, is not listed; an allocation counts from its date until it is voided.
// A document date picked as a calendar day is stored as that day's UTC
// midnight and is compared as a day, as the journal dates it (accountingDay);
// west of UTC the next day's midnight is still inside "today".
// An allocation's amount is in its invoice's currency. Of a payment in that
// currency it spends that amount; of a payment in another (base cash settling
// a foreign invoice) it spends the amount at the invoice's rate, as
// party_open_balance counts it. A refund (credit_refund_allocations) takes
// what it paid back off a credit note or a payment from its date until it is
// voided, in the credit's own currency. $9 narrows the list to one party
// (” = all).
const openItemsSQL = `
WITH docs AS (
	SELECT i.id, COALESCE(i.invoice_type, 'sales') AS invoice_type, COALESCE(i.invoice_number, '') AS number,
	       COALESCE(CASE WHEN $8 = 'payable' THEN i.supplier_id ELSE i.customer_id END, '') AS party_id,
	       COALESCE(i.invoice_date, i.created_at) AS doc_date,
	       COALESCE(i.due_at, i.invoice_date, i.created_at) AS due_date,
	       COALESCE(NULLIF(i.exchange_rate, 0), 1) AS rate, COALESCE(i.currency, '') AS currency,
	       COALESCE(i.balance_due, 0) AS balance_due
	FROM invoices i` + invoiceReversalHistoryJoin + `
	WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.deleted_at IS NULL
	  AND COALESCE(i.invoice_type, 'sales') IN ($3, $4)
	  AND ($9 = '' OR CASE WHEN $8 = 'payable' THEN i.supplier_id ELSE i.customer_id END = $9)
	  AND COALESCE(i.status, '') <> 'draft'
	  AND (COALESCE(i.status, '') NOT IN ('cancelled', 'canceled', 'voided', 'void')
	       OR COALESCE(i.voided_at, reversal.created_at) > $6)
	  AND CASE WHEN (i.invoice_date AT TIME ZONE 'UTC')::time = '00:00:00'
	           THEN (i.invoice_date AT TIME ZONE 'UTC')::date <= $7
	           ELSE COALESCE(i.invoice_date, i.created_at) <= $6 END
)
SELECT kind, id, item_type, number, party_id, doc_date, due_date, currency,
       (open_amount * rate)::float8, open_amount::float8
FROM (
SELECT 'invoice' AS kind, d.id, d.invoice_type AS item_type, d.number, d.party_id, d.doc_date, d.due_date, d.currency, d.rate,
       ((d.balance_due
         + COALESCE((SELECT SUM(a.amount) FROM invoice_allocations a
                     WHERE a.tenant_id = $1::uuid AND a.company_id = $2
                       AND ((d.invoice_type = $3 AND a.invoice_id = d.id) OR (d.invoice_type = $4 AND a.source_type = 'credit_note' AND a.source_id = d.id))
                       AND a.voided_at IS NULL AND a.allocated_on > $7), 0)
         - COALESCE((SELECT SUM(a.amount) FROM invoice_allocations a
                     WHERE a.tenant_id = $1::uuid AND a.company_id = $2
                       AND ((d.invoice_type = $3 AND a.invoice_id = d.id) OR (d.invoice_type = $4 AND a.source_type = 'credit_note' AND a.source_id = d.id))
                       AND a.voided_at IS NOT NULL AND a.allocated_on <= $7 AND a.voided_at > $6), 0)
         + COALESCE((SELECT SUM(rf.amount) FROM credit_refund_allocations rf
                     WHERE rf.tenant_id = $1::uuid AND rf.company_id = $2 AND d.invoice_type = $4
                       AND rf.source_type = 'credit_note' AND rf.source_id = d.id
                       AND rf.voided_at IS NULL AND rf.allocated_on > $7), 0)
         - COALESCE((SELECT SUM(rf.amount) FROM credit_refund_allocations rf
                     WHERE rf.tenant_id = $1::uuid AND rf.company_id = $2 AND d.invoice_type = $4
                       AND rf.source_type = 'credit_note' AND rf.source_id = d.id
                       AND rf.voided_at IS NOT NULL AND rf.allocated_on <= $7 AND rf.voided_at > $6), 0))
        * CASE WHEN d.invoice_type = $4 THEN -1 ELSE 1 END) AS open_amount
FROM docs d
UNION ALL
SELECT 'payment', p.id, COALESCE(p.payment_type, ''), COALESCE(p.payment_number, ''),
       COALESCE(CASE WHEN $8 = 'payable' THEN p.supplier_id ELSE p.customer_id END, ''),
       COALESCE(p.paid_at, p.created_at), COALESCE(p.paid_at, p.created_at),
       COALESCE(p.currency, ''), COALESCE(NULLIF(p.exchange_rate, 0), 1),
       (-(p.amount - COALESCE((SELECT SUM(a.amount * CASE
                                    WHEN COALESCE(NULLIF(upper(btrim(i.currency)), ''), upper(btrim(c.currency))) =
                                         COALESCE(NULLIF(upper(btrim(p.currency)), ''), upper(btrim(c.currency))) THEN 1
                                    ELSE COALESCE(NULLIF(i.exchange_rate, 0), 1) / COALESCE(NULLIF(p.exchange_rate, 0), 1) END)
                                FROM invoice_allocations a
                                JOIN invoices i ON i.id = a.invoice_id AND i.tenant_id = a.tenant_id AND i.company_id = a.company_id
                                WHERE a.tenant_id = p.tenant_id AND a.company_id = p.company_id
                                  AND a.source_type = 'payment' AND a.source_id = p.id
                                  AND a.allocated_on <= $7 AND (a.voided_at IS NULL OR a.voided_at > $6)), 0)
            - COALESCE((SELECT SUM(rf.amount) FROM credit_refund_allocations rf
                        WHERE rf.tenant_id = p.tenant_id AND rf.company_id = p.company_id
                          AND rf.source_type = 'payment' AND rf.source_id = p.id
                          AND rf.allocated_on <= $7 AND (rf.voided_at IS NULL OR rf.voided_at > $6)), 0)))
FROM payments p
JOIN companies c ON c.id = p.company_id AND c.tenant_id = p.tenant_id
WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.deleted_at IS NULL
  AND p.payment_type = ANY($5::text[])
  AND ($9 = '' OR CASE WHEN $8 = 'payable' THEN p.supplier_id ELSE p.customer_id END = $9)
  AND ((p.status = 'completed' AND p.voided_at IS NULL) OR (p.voided_at IS NOT NULL AND p.voided_at > $6))
  AND CASE WHEN (p.paid_at AT TIME ZONE 'UTC')::time = '00:00:00'
           THEN (p.paid_at AT TIME ZONE 'UTC')::date <= $7
           ELSE COALESCE(p.paid_at, p.created_at) <= $6 END
) items`

// OpenItems lists the receivable ("receivable") or payable ("payable") open
// items as of asOf, with amounts in base currency: positive what the party
// owes (or is owed on a bill), negative its credits.
func (r *PostgresRepository) OpenItems(ctx context.Context, tenantID, companyID, side string, asOf time.Time) ([]financetypes.OpenItemRow, error) {
	return r.PartyOpenItems(ctx, tenantID, companyID, side, "", asOf)
}

// PartyOpenItems is OpenItems of one customer or supplier ("" = every party):
// a statement reads its customer's items, not the company's.
func (r *PostgresRepository) PartyOpenItems(ctx context.Context, tenantID, companyID, side, partyID string, asOf time.Time) ([]financetypes.OpenItemRow, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	debit, credit, paymentTypes := "sales", "credit_note", financetypes.ReceivablePaymentTypes
	if side == financetypes.SidePayable {
		debit, credit, paymentTypes = "purchase", "purchase_credit_note", financetypes.PayablePaymentTypes
	}
	day := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, time.UTC)
	rows, err := r.Querier(ctx).Query(ctx, openItemsSQL, tenantID, companyID, debit, credit, paymentTypes, asOf, day, side, strings.TrimSpace(partyID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.OpenItemRow
	for rows.Next() {
		var it financetypes.OpenItemRow
		if err := rows.Scan(&it.Kind, &it.ID, &it.Type, &it.Number, &it.PartyID, &it.Date, &it.DueDate, &it.Currency, &it.Amount, &it.ForeignAmount); err != nil {
			return nil, err
		}
		if it.Amount > 0.00005 || it.Amount < -0.00005 {
			out = append(out, it)
		}
	}
	return out, rows.Err()
}
