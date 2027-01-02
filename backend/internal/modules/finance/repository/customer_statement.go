package repository

import (
	"context"
	"fmt"
	"time"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

const autoApplyPaymentLimit = 200

// UnappliedReceiptIDs lists a customer's completed receipts that still have
// an unapplied part, oldest first: the credits a newly issued invoice can be
// settled with.
func (r *PostgresRepository) UnappliedReceiptIDs(ctx context.Context, tenantID, companyID, customerID string) ([]string, error) {
	return r.unappliedPaymentIDs(ctx, tenantID, companyID, "customer_id", []string{"receipt"}, customerID, autoApplyPaymentLimit)
}

// UnappliedDisbursementIDs lists the completed payments to a supplier that
// still have an unapplied part, oldest first: the credit a newly issued bill
// can be settled with.
func (r *PostgresRepository) UnappliedDisbursementIDs(ctx context.Context, tenantID, companyID, supplierID string) ([]string, error) {
	return r.unappliedPaymentIDs(ctx, tenantID, companyID, "supplier_id", []string{"disbursement"}, supplierID, autoApplyPaymentLimit)
}

// unappliedPaymentIDs: partyColumn is one of the two fixed column names above.
// What a refund paid back of a payment is no longer unapplied.
func (r *PostgresRepository) unappliedPaymentIDs(
	ctx context.Context, tenantID, companyID, partyColumn string, paymentTypes []string, partyID string, limit int,
) ([]string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT p.id::text
		FROM payments p
		CROSS JOIN LATERAL (
		  SELECT COALESCE(NULLIF(upper((SELECT c.currency FROM companies c WHERE c.tenant_id = $1::uuid AND c.id = $2 LIMIT 1)), ''), 'EGP') AS currency
		) co
		WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.`+partyColumn+` = $3 AND p.deleted_at IS NULL
		  AND p.payment_type = ANY($4::text[]) AND p.status = 'completed' AND p.voided_at IS NULL
		  AND p.amount > COALESCE((
		    -- Allocations are in their invoice's currency. A payment in the
		    -- base currency is measured in base (each allocation at its
		    -- invoice's rate), as auto-apply measures it; a foreign one is
		    -- applied only to invoices in its own currency.
		    SELECT SUM(CASE
		      WHEN COALESCE(NULLIF(upper(p.currency), ''), co.currency) = co.currency
		        THEN a.amount * COALESCE(NULLIF(i.exchange_rate, 0), 1)
		      ELSE a.amount END)
		    FROM invoice_allocations a
		    LEFT JOIN invoices i ON i.tenant_id = a.tenant_id AND i.company_id = a.company_id AND i.id = a.invoice_id
		    WHERE a.tenant_id = p.tenant_id AND a.company_id = p.company_id
		      AND a.source_type = 'payment' AND a.source_id = p.id::text AND a.voided_at IS NULL), 0)
		  + COALESCE((
		    -- Refunds are in the payment's own currency.
		    SELECT SUM(rf.amount) FROM credit_refund_allocations rf
		    WHERE rf.tenant_id = p.tenant_id AND rf.company_id = p.company_id
		      AND rf.source_type = 'payment' AND rf.source_id = p.id::text AND rf.voided_at IS NULL), 0) + 0.00005
		ORDER BY COALESCE(p.paid_at, p.created_at), p.id
		LIMIT $5`, tenantID, companyID, partyID, paymentTypes, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// statementDay is the calendar day of a document timestamp ($6 is the
// company's timezone): a date picked as a day is stored as its UTC midnight
// and is that day; any other instant is its day in the company's timezone.
const statementDay = `CASE WHEN (%[1]s AT TIME ZONE 'UTC')::time = '00:00:00'
	THEN (%[1]s AT TIME ZONE 'UTC')::date ELSE (%[1]s AT TIME ZONE $6)::date END`

// customerStatementSQL lists what moved a customer's receivable between two
// days, in base currency (positive raises what they owe): issued invoices and
// credit notes at what they put on the account (a till sale's invoice only
// its part left on account), receipts and settlements, refunds of the
// customer's credit, return credits taken off invoices, and the voids of each
// on the day they were voided. It follows
// the open-items rules, so the opening balance plus these lines is the
// closing balance (up to realized exchange differences). Within a day the
// moves follow the order they were recorded in.
// A return credit is numbered after its return; the sales module owns the
// returns, so their numbers come in as $7 (return ids) and $8 (numbers).
var customerStatementSQL = `
WITH docs AS (
	SELECT i.id, COALESCE(i.invoice_type, 'sales') AS invoice_type, COALESCE(i.invoice_number, '') AS number,
	       i.sale_id IS NOT NULL AS till_sale, COALESCE(i.status, '') AS status,
	       COALESCE(i.invoice_date, i.created_at) AS doc_at, i.created_at, i.due_at,
	       COALESCE(i.voided_at, reversal.created_at) AS voided_at,
	       COALESCE(NULLIF(i.exchange_rate, 0), 1) AS rate,
	       (COALESCE(i.balance_due, 0) + COALESCE((SELECT SUM(a.amount) FROM invoice_allocations a
	          WHERE a.tenant_id = i.tenant_id AND a.company_id = i.company_id AND a.voided_at IS NULL
	            AND ((COALESCE(i.invoice_type, 'sales') = 'sales' AND a.invoice_id = i.id)
	              OR (i.invoice_type = 'credit_note' AND a.source_type = 'credit_note' AND a.source_id = i.id::text))), 0)
	        + COALESCE((SELECT SUM(rf.amount) FROM credit_refund_allocations rf
	          WHERE rf.tenant_id = i.tenant_id AND rf.company_id = i.company_id AND rf.voided_at IS NULL
	            AND i.invoice_type = 'credit_note' AND rf.source_type = 'credit_note' AND rf.source_id = i.id::text), 0))
	       * CASE WHEN i.invoice_type = 'credit_note' THEN -1 ELSE 1 END AS on_account
	FROM invoices i` + invoiceReversalHistoryJoin + `
	WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.customer_id = $3 AND i.deleted_at IS NULL
	  AND COALESCE(i.invoice_type, 'sales') IN ('sales', 'credit_note')
	  AND COALESCE(i.status, '') <> 'draft'
	  AND (COALESCE(i.status, '') NOT IN ('cancelled', 'canceled', 'voided', 'void')
	       OR COALESCE(i.voided_at, reversal.created_at) IS NOT NULL)
)
SELECT kind, id, number, day, due_day, amount FROM (
	SELECT CASE WHEN d.invoice_type = 'credit_note' THEN 'credit_note' WHEN d.till_sale THEN 'sale' ELSE 'invoice' END AS kind,
	       d.id::text AS id, d.number, ` + sprintfDay("d.doc_at") + ` AS day, d.created_at AS at,
	       ` + sprintfDay("COALESCE(d.due_at, d.doc_at)") + ` AS due_day,
	       (d.on_account * d.rate)::float8 AS amount
	FROM docs d
	UNION ALL
	SELECT CASE WHEN d.invoice_type = 'credit_note' THEN 'credit_note_void' ELSE 'invoice_void' END,
	       d.id::text, d.number, (d.voided_at AT TIME ZONE $6)::date, d.voided_at, NULL::date, (-d.on_account * d.rate)::float8
	FROM docs d WHERE d.status IN ('cancelled', 'canceled', 'voided', 'void') AND d.voided_at IS NOT NULL
	UNION ALL
	SELECT CASE WHEN p.payment_type = 'customer_refund' THEN 'refund' ELSE 'payment' END,
	       p.id::text, COALESCE(p.payment_number, ''), ` + sprintfDay("COALESCE(p.paid_at, p.created_at)") + `,
	       p.created_at, NULL::date,
	       (CASE WHEN p.payment_type = 'customer_refund' THEN 1 ELSE -1 END
	        * p.amount * COALESCE(NULLIF(p.exchange_rate, 0), 1))::float8
	FROM payments p
	WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.customer_id = $3 AND p.deleted_at IS NULL
	  AND p.payment_type IN ('receipt', 'customer_settlement', 'customer_refund')
	  AND ((p.status = 'completed' AND p.voided_at IS NULL) OR p.voided_at IS NOT NULL)
	UNION ALL
	SELECT CASE WHEN p.payment_type = 'customer_refund' THEN 'refund_void' ELSE 'payment_void' END,
	       p.id::text, COALESCE(p.payment_number, ''), (p.voided_at AT TIME ZONE $6)::date, p.voided_at, NULL::date,
	       (CASE WHEN p.payment_type = 'customer_refund' THEN -1 ELSE 1 END
	        * p.amount * COALESCE(NULLIF(p.exchange_rate, 0), 1))::float8
	FROM payments p
	WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.customer_id = $3 AND p.deleted_at IS NULL
	  AND p.payment_type IN ('receipt', 'customer_settlement', 'customer_refund') AND p.voided_at IS NOT NULL
	UNION ALL
	SELECT 'return', a.source_id, COALESCE(r.return_number, ''), a.allocated_on, a.created_at, NULL::date,
	       (-a.amount * COALESCE(NULLIF(i.exchange_rate, 0), 1))::float8
	FROM invoice_allocations a
	JOIN invoices i ON i.id = a.invoice_id AND i.tenant_id = a.tenant_id AND i.company_id = a.company_id
	LEFT JOIN unnest($7::text[], $8::text[]) AS r(id, return_number) ON r.id = a.source_id
	WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND i.customer_id = $3 AND a.source_type = 'return'
	UNION ALL
	SELECT 'return_void', a.source_id, COALESCE(r.return_number, ''), (a.voided_at AT TIME ZONE $6)::date, a.voided_at, NULL::date,
	       (a.amount * COALESCE(NULLIF(i.exchange_rate, 0), 1))::float8
	FROM invoice_allocations a
	JOIN invoices i ON i.id = a.invoice_id AND i.tenant_id = a.tenant_id AND i.company_id = a.company_id
	LEFT JOIN unnest($7::text[], $8::text[]) AS r(id, return_number) ON r.id = a.source_id
	WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND i.customer_id = $3 AND a.source_type = 'return' AND a.voided_at IS NOT NULL
	UNION ALL
	SELECT 'deposit', p.id, COALESCE(p.payment_number, ''), a.allocated_on, a.created_at, NULL::date,
	       (-a.amount * COALESCE(NULLIF(i.exchange_rate, 0), 1))::float8
	FROM invoice_allocations a
	JOIN invoices i ON i.id = a.invoice_id AND i.tenant_id = a.tenant_id AND i.company_id = a.company_id
	JOIN payments p ON p.id = a.source_id AND p.tenant_id = a.tenant_id AND p.company_id = a.company_id
	WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND i.customer_id = $3 AND a.source_type = 'payment' AND p.payment_type = 'customer_deposit'
	UNION ALL
	SELECT 'deposit_void', p.id, COALESCE(p.payment_number, ''), (a.voided_at AT TIME ZONE $6)::date, a.voided_at, NULL::date,
	       (a.amount * COALESCE(NULLIF(i.exchange_rate, 0), 1))::float8
	FROM invoice_allocations a
	JOIN invoices i ON i.id = a.invoice_id AND i.tenant_id = a.tenant_id AND i.company_id = a.company_id
	JOIN payments p ON p.id = a.source_id AND p.tenant_id = a.tenant_id AND p.company_id = a.company_id
	WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND i.customer_id = $3 AND a.source_type = 'payment' AND p.payment_type = 'customer_deposit' AND a.voided_at IS NOT NULL
) moves
WHERE day BETWEEN $4::date AND $5::date AND abs(amount) > 0.00005
ORDER BY day, at, number, id`

func sprintfDay(expr string) string {
	return "(" + fmt.Sprintf(statementDay, expr) + ")"
}

// CustomerStatementReturnIDs lists the returns whose credits were taken off
// the customer's invoices (the return moves of a statement).
func (r *PostgresRepository) CustomerStatementReturnIDs(ctx context.Context, tenantID, companyID, customerID string) ([]string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT DISTINCT a.source_id
		FROM invoice_allocations a
		JOIN invoices i ON i.id = a.invoice_id AND i.tenant_id = a.tenant_id AND i.company_id = a.company_id
		WHERE a.tenant_id = $1::uuid AND a.company_id = $2 AND i.customer_id = $3 AND a.source_type = 'return'
		  AND a.source_id IS NOT NULL`, tenantID, companyID, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// CustomerStatementLines lists what moved a customer's receivable from one
// day to another (inclusive) in the company's timezone, oldest first.
// returnNumbers maps return ids to their numbers (from the sales module); a
// return without one shows no number.
func (r *PostgresRepository) CustomerStatementLines(ctx context.Context, tenantID, companyID, customerID string, from, to time.Time, timezone string, returnNumbers map[string]string) ([]financetypes.StatementMove, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	if timezone == "" {
		timezone = "UTC"
	}
	returnIDs := make([]string, 0, len(returnNumbers))
	numbers := make([]string, 0, len(returnNumbers))
	for id, number := range returnNumbers {
		returnIDs = append(returnIDs, id)
		numbers = append(numbers, number)
	}
	rows, err := r.Querier(ctx).Query(ctx, customerStatementSQL, tenantID, companyID, customerID,
		from.Format(time.DateOnly), to.Format(time.DateOnly), timezone, returnIDs, numbers)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.StatementMove
	for rows.Next() {
		var m financetypes.StatementMove
		var due *time.Time
		if err := rows.Scan(&m.Kind, &m.ID, &m.Number, &m.Day, &due, &m.Amount); err != nil {
			return nil, err
		}
		if due != nil {
			m.DueDay = *due
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
