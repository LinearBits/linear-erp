package repository

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// DepositRepository keeps what became of the money customers paid before the
// sale, and what the invoices of a sales order bill and settled.
type DepositRepository interface {
	CreateDepositUse(ctx context.Context, u *financetypes.DepositUse) error
	DepositUses(ctx context.Context, tenantID, companyID string, depositIDs []string) ([]financetypes.DepositUse, error)
	LiveDepositUsesOfInvoice(ctx context.Context, tenantID, companyID, invoiceID string) ([]financetypes.DepositUse, error)
	LiveDepositUsesOfRefund(ctx context.Context, tenantID, companyID, refundID string) ([]financetypes.DepositUse, error)
	VoidDepositUse(ctx context.Context, tenantID, companyID, useID, userID string) (bool, error)
	VoidInvoiceAllocation(ctx context.Context, tenantID, companyID, allocationID string) (*financetypes.InvoiceAllocation, error)
	MoveDeposits(ctx context.Context, tenantID, companyID, fromType, fromID, toType, toID, toNumber string) error
	OrderSettlement(ctx context.Context, tenantID, companyID, orderID string) (financetypes.OrderSettlement, error)
	DocumentsMoney(ctx context.Context, tenantID, companyID, docType string, ids []string) (map[string]plugincaps.DocumentMoney, error)
}

const depositUseColumns = `id, deposit_id, kind, amount::float8, tax_amount::float8, used_on,
	COALESCE(invoice_id, ''), COALESCE(allocation_id, ''), COALESCE(refund_id, ''), COALESCE(account_id, ''),
	COALESCE(reason, ''), COALESCE(idempotency_key, ''), COALESCE(created_by, ''), voided_at IS NOT NULL, COALESCE(sale_id, '')`

// CreateDepositUse records part of a deposit as used.
func (r *PostgresRepository) CreateDepositUse(ctx context.Context, u *financetypes.DepositUse) error {
	if err := r.ResolveScope(ctx, &u.TenantID, &u.CompanyID); err != nil {
		return err
	}
	// The deposit is written with its use: a transaction that read what it held
	// before this one cannot lock it any more and runs again.
	return r.Querier(ctx).QueryRow(ctx, `
		WITH deposit AS (UPDATE payments SET updated_at = now() WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3)
		INSERT INTO deposit_uses (tenant_id, company_id, deposit_id, kind, amount, tax_amount, used_on,
			invoice_id, allocation_id, refund_id, account_id, reason, idempotency_key, created_by, sale_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''),
			NULLIF($12, ''), NULLIF($13, ''), NULLIF($14, ''), NULLIF($15, ''))
		RETURNING id`,
		u.TenantID, u.CompanyID, u.DepositID, u.Kind,
		postgres.NumericFromFloat64(u.Amount), postgres.NumericFromFloat64(u.TaxAmount), u.UsedOn,
		u.InvoiceID, u.AllocationID, u.RefundID, u.AccountID, u.Reason, u.IdempotencyKey, u.CreatedBy, u.SaleID).Scan(&u.ID)
}

// DepositUses returns the uses of the given deposits in the order they were
// made, those taken back among them.
func (r *PostgresRepository) DepositUses(ctx context.Context, tenantID, companyID string, depositIDs []string) ([]financetypes.DepositUse, error) {
	if len(depositIDs) == 0 {
		return nil, nil
	}
	return r.depositUses(ctx, tenantID, companyID, `
		SELECT `+depositUseColumns+` FROM deposit_uses
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deposit_id = ANY($3::text[])
		ORDER BY created_at, id`, depositIDs)
}

// LiveDepositUsesOfInvoice returns what deposits settled of an invoice;
// LiveDepositUsesOfRefund what a refund paid back.
func (r *PostgresRepository) LiveDepositUsesOfInvoice(ctx context.Context, tenantID, companyID, invoiceID string) ([]financetypes.DepositUse, error) {
	return r.depositUses(ctx, tenantID, companyID, `
		SELECT `+depositUseColumns+` FROM deposit_uses
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND voided_at IS NULL
		ORDER BY created_at, id`, invoiceID)
}

func (r *PostgresRepository) LiveDepositUsesOfRefund(ctx context.Context, tenantID, companyID, refundID string) ([]financetypes.DepositUse, error) {
	return r.depositUses(ctx, tenantID, companyID, `
		SELECT `+depositUseColumns+` FROM deposit_uses
		WHERE tenant_id = $1::uuid AND company_id = $2 AND refund_id = $3 AND voided_at IS NULL
		ORDER BY created_at, id`, refundID)
}

func (r *PostgresRepository) depositUses(ctx context.Context, tenantID, companyID, sql string, arg any) ([]financetypes.DepositUse, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, sql, tenantID, companyID, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.DepositUse
	for rows.Next() {
		u := financetypes.DepositUse{TenantID: tenantID, CompanyID: companyID}
		if err := rows.Scan(&u.ID, &u.DepositID, &u.Kind, &u.Amount, &u.TaxAmount, &u.UsedOn,
			&u.InvoiceID, &u.AllocationID, &u.RefundID, &u.AccountID, &u.Reason, &u.IdempotencyKey, &u.CreatedBy, &u.Voided, &u.SaleID); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// VoidDepositUse takes a live use back; false when it was taken back before.
func (r *PostgresRepository) VoidDepositUse(ctx context.Context, tenantID, companyID, useID, userID string) (bool, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return false, err
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		WITH deposit AS (
			UPDATE payments SET updated_at = now() WHERE tenant_id = $1::uuid AND company_id = $2
			  AND id = (SELECT deposit_id FROM deposit_uses WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3))
		UPDATE deposit_uses SET voided_at = now(), voided_by = NULLIF($4, '')
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND voided_at IS NULL`,
		tenantID, companyID, useID, userID)
	return tag.RowsAffected() > 0, err
}

// VoidInvoiceAllocation voids one live allocation and returns it, nil when it
// was voided before.
func (r *PostgresRepository) VoidInvoiceAllocation(ctx context.Context, tenantID, companyID, allocationID string) (*financetypes.InvoiceAllocation, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.scanAllocations(ctx, `
		UPDATE invoice_allocations SET voided_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND voided_at IS NULL
		RETURNING id, invoice_id, source_type, source_id, amount::float8, allocated_on, COALESCE(idempotency_key, '')`,
		tenantID, companyID, allocationID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// MoveDeposits points the deposits and deposit refunds of one document at
// another.
func (r *PostgresRepository) MoveDeposits(ctx context.Context, tenantID, companyID, fromType, fromID, toType, toID, toNumber string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE payments SET reference_type = $5, reference_id = $6, updated_at = now(),
			raw_payload = raw_payload || jsonb_build_object('document_number', $7::text)
		WHERE tenant_id = $1::uuid AND company_id = $2 AND reference_type = $3 AND reference_id = $4
		  AND payment_type IN ('customer_deposit', 'deposit_refund') AND deleted_at IS NULL`,
		tenantID, companyID, fromType, fromID, toType, toID, toNumber)
	return err
}

// OrderSettlement sums a sales order's issued invoices.
func (r *PostgresRepository) OrderSettlement(ctx context.Context, tenantID, companyID, orderID string) (financetypes.OrderSettlement, error) {
	var out financetypes.OrderSettlement
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return out, err
	}
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(total), 0)::float8, COALESCE(SUM(amount_paid), 0)::float8, COALESCE(SUM(balance_due), 0)::float8
		FROM invoices
		WHERE tenant_id = $1::uuid AND company_id = $2 AND sales_order_id = $3 AND deleted_at IS NULL
		  AND COALESCE(invoice_type, 'sales') = 'sales' AND status IN ('sent', 'partially_paid', 'paid', 'overdue')`,
		tenantID, companyID, orderID).Scan(&out.Invoices, &out.Invoiced, &out.Settled, &out.Due)
	return out, err
}

// DocumentsMoney sums, by document, what its deposits still hold and what the
// issued invoices of a sales order have settled.
func (r *PostgresRepository) DocumentsMoney(ctx context.Context, tenantID, companyID, docType string, ids []string) (map[string]plugincaps.DocumentMoney, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT d.id,
			COALESCE((
				SELECT SUM(p.amount - COALESCE((
					SELECT SUM(u.amount) FROM deposit_uses u
					WHERE u.tenant_id = p.tenant_id AND u.company_id = p.company_id AND u.deposit_id = p.id AND u.voided_at IS NULL), 0))
				FROM payments p
				WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.payment_type = 'customer_deposit'
				  AND p.reference_type = $3 AND p.reference_id = d.id AND p.deleted_at IS NULL
				  AND p.status = 'completed' AND p.voided_at IS NULL AND NOT COALESCE(p.voided, false)), 0)::float8,
			COALESCE((
				SELECT SUM(i.amount_paid) FROM invoices i
				WHERE $3 = 'sales_order' AND i.tenant_id = $1::uuid AND i.company_id = $2 AND i.sales_order_id = d.id AND i.deleted_at IS NULL
				  AND COALESCE(i.invoice_type, 'sales') = 'sales' AND i.status IN ('sent', 'partially_paid', 'paid', 'overdue')), 0)::float8
		FROM unnest($4::text[]) AS d(id)`, tenantID, companyID, docType, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]plugincaps.DocumentMoney, len(ids))
	for rows.Next() {
		var id string
		var m plugincaps.DocumentMoney
		if err := rows.Scan(&id, &m.Held, &m.Settled); err != nil {
			return nil, err
		}
		out[id] = m
	}
	return out, rows.Err()
}
