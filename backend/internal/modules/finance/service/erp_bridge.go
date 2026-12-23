package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ExternalInvoiceSummary captures an invoice's customer, currency, total, and
// already-credited amount for refund posting.
type ExternalInvoiceSummary struct {
	CustomerID   string
	CustomerName string
	Currency     string
	Total        float64
	Credited     float64
}

// LivePayment is a completed, unvoided incoming receipt against an invoice.
type LivePayment struct {
	ID     string
	Amount float64
}

// FindInvoiceByExternalRef finds an invoice booked for an external source and
// reference, deleted ones included so removed bookings stay removed.
func FindInvoiceByExternalRef(ctx context.Context, q pgx.Tx, tenantID, companyID, source, ref string) (id, number string, found bool, err error) {
	err = q.QueryRow(ctx, `
		SELECT id, COALESCE(invoice_number, '') FROM invoices
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND external_source = $3 AND external_ref = $4`,
		tenantID, companyID, source, ref).Scan(&id, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("find booking of %s: %w", ref, err)
	}
	return id, number, true, nil
}

// LoadInvoiceCreditSummary reads an invoice together with the sum of its live
// credit notes.
func LoadInvoiceCreditSummary(ctx context.Context, q pgx.Tx, tenantID, companyID, invoiceID string) (ExternalInvoiceSummary, error) {
	var out ExternalInvoiceSummary
	err := q.QueryRow(ctx, `
		SELECT COALESCE(i.customer_id, ''), COALESCE(i.customer_name, ''), COALESCE(i.currency, ''), COALESCE(i.total, 0),
		       COALESCE((SELECT sum(cn.total) FROM invoices cn
		                  WHERE cn.tenant_id = i.tenant_id AND cn.company_id = i.company_id
		                    AND cn.credited_invoice_id = i.id AND cn.invoice_type = 'credit_note'
		                    AND cn.deleted_at IS NULL AND cn.status NOT IN ('draft', 'cancelled', 'voided')), 0)
		  FROM invoices i
		 WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.id = $3`,
		tenantID, companyID, invoiceID).Scan(&out.CustomerID, &out.CustomerName, &out.Currency, &out.Total, &out.Credited)
	if err != nil {
		return ExternalInvoiceSummary{}, err
	}
	return out, nil
}

// LoadCreditNoteAppliedAmount returns how much of a credit note has already
// been applied (total - balance_due).
func LoadCreditNoteAppliedAmount(ctx context.Context, q pgx.Tx, tenantID, companyID, noteID string) (float64, error) {
	var applied float64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(total, 0) - COALESCE(balance_due, 0) FROM invoices
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`,
		tenantID, companyID, noteID).Scan(&applied); err != nil {
		return 0, fmt.Errorf("load credit note %s: %w", noteID, err)
	}
	return applied, nil
}

// ListLiveInvoicePayments lists live completed incoming receipts for an invoice
// along with their summed amount.
func ListLiveInvoicePayments(ctx context.Context, q pgx.Tx, tenantID, companyID, invoiceID string) ([]LivePayment, float64, error) {
	rows, err := q.Query(ctx, `
		SELECT id, amount FROM payments
		 WHERE tenant_id = $1::uuid AND company_id = $2
		   AND reference_type = 'invoice' AND reference_id = $3
		   AND deleted_at IS NULL AND voided_at IS NULL AND NOT COALESCE(voided, false)
		   AND status = 'completed' AND direction = 'in'
		 ORDER BY created_at, id`, tenantID, companyID, invoiceID)
	if err != nil {
		return nil, 0, fmt.Errorf("list receipts of %s: %w", invoiceID, err)
	}
	defer rows.Close()
	var out []LivePayment
	var paid float64
	for rows.Next() {
		var p LivePayment
		if err := rows.Scan(&p.ID, &p.Amount); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
		paid += p.Amount
	}
	return out, paid, rows.Err()
}
