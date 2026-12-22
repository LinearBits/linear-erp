package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// InsertFundTransfer records a posted transfer.
func (r *PostgresRepository) InsertFundTransfer(ctx context.Context, t *financetypes.FundTransfer) error {
	if err := r.ResolveScope(ctx, &t.TenantID, &t.CompanyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO fund_transfers (id, tenant_id, company_id, transfer_number, kind, status, transfer_date,
			from_account_id, to_account_id, amount, currency, received_amount, received_currency,
			fee_amount, fee_account_id, reference, notes, journal_id, created_by_id)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NULLIF($15, ''), $16, $17, $18, NULLIF($19, ''))`,
		t.ID, t.TenantID, t.CompanyID, t.TransferNumber, t.Kind, t.Status, t.TransferDate,
		t.FromAccountID, t.ToAccountID, postgres.NumericFromFloat64(t.Amount), t.Currency,
		postgres.NumericFromFloat64(t.ReceivedAmount), t.ReceivedCurrency,
		postgres.NumericFromFloat64(t.FeeAmount), t.FeeAccountID, t.Reference, t.Notes, t.JournalID, t.CreatedByID)
	return err
}

// LockFundTransfer reads a transfer of the company under a row lock, or nil.
func (r *PostgresRepository) LockFundTransfer(ctx context.Context, tenantID, companyID, id string) (*financetypes.FundTransfer, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	t := financetypes.FundTransfer{TenantID: tenantID, CompanyID: companyID}
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT id, transfer_number, kind, status, transfer_date, from_account_id, to_account_id,
			amount::float8, currency, received_amount::float8, received_currency, fee_amount::float8,
			COALESCE(fee_account_id, ''), reference, notes, COALESCE(journal_id, ''), COALESCE(void_journal_id, ''),
			void_reason, voided_at, COALESCE(voided_by_id, ''), COALESCE(created_by_id, '')
		FROM fund_transfers
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3
		FOR UPDATE`, tenantID, companyID, id).Scan(
		&t.ID, &t.TransferNumber, &t.Kind, &t.Status, &t.TransferDate, &t.FromAccountID, &t.ToAccountID,
		&t.Amount, &t.Currency, &t.ReceivedAmount, &t.ReceivedCurrency, &t.FeeAmount,
		&t.FeeAccountID, &t.Reference, &t.Notes, &t.JournalID, &t.VoidJournalID,
		&t.VoidReason, &t.VoidedAt, &t.VoidedByID, &t.CreatedByID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// MarkFundTransferVoided records the reversal of a posted transfer.
func (r *PostgresRepository) MarkFundTransferVoided(ctx context.Context, t *financetypes.FundTransfer) error {
	if err := r.ResolveScope(ctx, &t.TenantID, &t.CompanyID); err != nil {
		return err
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE fund_transfers
		SET status = 'voided', void_journal_id = $4, void_reason = $5, voided_at = $6, voided_by_id = NULLIF($7, ''), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND status = 'posted'`,
		t.TenantID, t.CompanyID, t.ID, t.VoidJournalID, t.VoidReason, t.VoidedAt, t.VoidedByID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("the transfer is already voided")
	}
	return nil
}
