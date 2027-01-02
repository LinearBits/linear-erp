package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
)

// PaymentCreditAllocations reads the live allocations used by a refund preview.
// Keep each source in posting order for the same currency rounding as a locked read.
func (r *PostgresRepository) PaymentCreditAllocations(ctx context.Context, tenantID, companyID string, ids []string) ([]financetypes.InvoiceAllocation, []financetypes.CreditRefundAllocation, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, nil, err
	}
	invoices, err := r.scanAllocations(ctx, `
		SELECT id, invoice_id, source_type, source_id, amount::float8, allocated_on, COALESCE(idempotency_key, '')
		FROM invoice_allocations
		WHERE tenant_id = $1::uuid AND company_id = $2 AND source_type = 'payment'
		  AND source_id = ANY($3::text[]) AND voided_at IS NULL
		ORDER BY source_id, allocated_on, created_at`, tenantID, companyID, ids)
	if err != nil {
		return nil, nil, err
	}
	refunds, err := r.scanCreditRefundAllocations(ctx, `
		SELECT id, refund_id, source_type, source_id, amount::float8, allocated_on, COALESCE(created_by, '')
		FROM credit_refund_allocations
		WHERE tenant_id = $1::uuid AND company_id = $2 AND source_type = 'payment'
		  AND source_id = ANY($3::text[]) AND voided_at IS NULL
		ORDER BY source_id, allocated_on, created_at`, tenantID, companyID, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("credit refunds: %w", err)
	}
	return invoices, refunds, nil
}

// CreateCreditRefundAllocation records that a refund paid back part of a
// credit note or of a payment's unapplied part.
func (r *PostgresRepository) CreateCreditRefundAllocation(ctx context.Context, a *financetypes.CreditRefundAllocation) error {
	if err := r.ResolveScope(ctx, &a.TenantID, &a.CompanyID); err != nil {
		return err
	}
	return r.Querier(ctx).QueryRow(ctx, `
		INSERT INTO credit_refund_allocations (tenant_id, company_id, refund_id, source_type, source_id, amount, allocated_on, created_by)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, NULLIF($8, ''))
		RETURNING id`,
		a.TenantID, a.CompanyID, a.RefundID, a.SourceType, a.SourceID,
		postgres.NumericFromFloat64(a.Amount), a.AllocatedOn, a.CreatedBy).Scan(&a.ID)
}

// CreditRefundAllocationsFrom returns the live refunds of a credit (what was
// paid back of it), oldest first.
func (r *PostgresRepository) CreditRefundAllocationsFrom(ctx context.Context, tenantID, companyID, sourceType, sourceID string) ([]financetypes.CreditRefundAllocation, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return r.scanCreditRefundAllocations(ctx, `
		SELECT id, refund_id, source_type, source_id, amount::float8, allocated_on, COALESCE(created_by, '') FROM credit_refund_allocations
		WHERE tenant_id = $1::uuid AND company_id = $2 AND source_type = $3 AND source_id = $4 AND voided_at IS NULL
		ORDER BY allocated_on, created_at`,
		tenantID, companyID, sourceType, sourceID)
}

// CreditRefundAllocationsOf returns the live credits a refund paid back, in
// the order it consumed them.
func (r *PostgresRepository) CreditRefundAllocationsOf(ctx context.Context, tenantID, companyID, refundID string) ([]financetypes.CreditRefundAllocation, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return r.scanCreditRefundAllocations(ctx, `
		SELECT id, refund_id, source_type, source_id, amount::float8, allocated_on, COALESCE(created_by, '') FROM credit_refund_allocations
		WHERE tenant_id = $1::uuid AND company_id = $2 AND refund_id = $3 AND voided_at IS NULL
		ORDER BY created_at, id`,
		tenantID, companyID, refundID)
}

// VoidCreditRefundAllocations voids what a refund consumed and returns it:
// the credits are open again.
func (r *PostgresRepository) VoidCreditRefundAllocations(ctx context.Context, tenantID, companyID, refundID string) ([]financetypes.CreditRefundAllocation, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return r.scanCreditRefundAllocations(ctx, `
		UPDATE credit_refund_allocations SET voided_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND refund_id = $3 AND voided_at IS NULL
		RETURNING id, refund_id, source_type, source_id, amount::float8, allocated_on, COALESCE(created_by, '')`,
		tenantID, companyID, refundID)
}

func (r *PostgresRepository) scanCreditRefundAllocations(ctx context.Context, sql string, args ...any) ([]financetypes.CreditRefundAllocation, error) {
	rows, err := r.Querier(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.CreditRefundAllocation
	for rows.Next() {
		var a financetypes.CreditRefundAllocation
		var on time.Time
		if err := rows.Scan(&a.ID, &a.RefundID, &a.SourceType, &a.SourceID, &a.Amount, &on, &a.CreatedBy); err != nil {
			return nil, err
		}
		a.AllocatedOn = on
		out = append(out, a)
	}
	return out, rows.Err()
}

// RefundablePaymentIDs lists a party's completed payments with an unapplied
// part, oldest first: a customer's receipts and settlements (side
// receivable), the payments to a supplier (payable). A refund pays them back.
func (r *PostgresRepository) RefundablePaymentIDs(ctx context.Context, tenantID, companyID, side, partyID string) ([]string, error) {
	partyColumn, paymentTypes := "customer_id", financetypes.ReceivablePaymentTypes
	if strings.TrimSpace(side) == financetypes.SidePayable {
		partyColumn, paymentTypes = "supplier_id", financetypes.PayablePaymentTypes
	}
	ids, err := r.unappliedPaymentIDs(
		ctx, tenantID, companyID, partyColumn, paymentTypes, partyID, pagination.MaxUnpagedRows+1,
	)
	if err != nil {
		return nil, fmt.Errorf("list refundable payments: %w", err)
	}
	if len(ids) > pagination.MaxUnpagedRows {
		return nil, apperr.Validation(fmt.Sprintf(
			"Refunds support up to %d open payments per customer or supplier. Apply outstanding payments to invoices or bills first.",
			pagination.MaxUnpagedRows,
		))
	}
	return ids, nil
}

// LockRefundPayments preserves the original payment timestamp and ID order, even across batches.
func (r *PostgresRepository) LockRefundPayments(ctx context.Context, tenantID, companyID string, ids []string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return errors.New("locking refund payments requires a transaction")
	}
	tag, err := tx.Exec(ctx, `
		SELECT p.id FROM unnest($3::text[]) WITH ORDINALITY AS requested(id, pos)
		JOIN payments p ON p.id = requested.id
		WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.deleted_at IS NULL
		ORDER BY requested.pos FOR UPDATE OF p`, tenantID, companyID, ids)
	if err != nil {
		return fmt.Errorf("lock refund payments: %w", err)
	}
	if tag.RowsAffected() != int64(len(ids)) {
		return apperr.Validation("A payment changed. Refresh the credit and try again.")
	}
	return nil
}
