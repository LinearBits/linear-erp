package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

const bankSignOffColumns = `id, account_id, period_start, statement_date, opening_balance::float8, closing_balance::float8,
	statement_total::float8, statement_lines, book_balance::float8, outstanding_total::float8, outstanding,
	earlier_ledger_ids, notes, status, completed_at, COALESCE(completed_by_id, ''),
	reopened_at, COALESCE(reopened_by_id, ''), reopen_reason`

func scanBankSignOff(row pgx.Row, b *financetypes.BankSignOff) error {
	var outstanding []byte
	if err := row.Scan(&b.ID, &b.AccountID, &b.PeriodStart, &b.StatementDate, &b.OpeningBalance, &b.ClosingBalance,
		&b.StatementTotal, &b.StatementLines, &b.BookBalance, &b.OutstandingTotal, &outstanding,
		&b.EarlierLedgerIDs, &b.Notes, &b.Status, &b.CompletedAt, &b.CompletedByID,
		&b.ReopenedAt, &b.ReopenedByID, &b.ReopenReason); err != nil {
		return err
	}
	return json.Unmarshal(outstanding, &b.Outstanding)
}

func (r *PostgresRepository) bankSignOff(ctx context.Context, tenantID, companyID, where string, args ...any) (*financetypes.BankSignOff, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	b := financetypes.BankSignOff{TenantID: tenantID, CompanyID: companyID}
	err := scanBankSignOff(r.Querier(ctx).QueryRow(ctx, `SELECT `+bankSignOffColumns+`
		FROM bank_sign_offs WHERE tenant_id = $1::uuid AND company_id = $2 AND `+where,
		append([]any{tenantID, companyID}, args...)...), &b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// CompletedBankSignOffs returns an account's first and last completed
// sign-offs, nil when it has none.
func (r *PostgresRepository) CompletedBankSignOffs(ctx context.Context, tenantID, companyID, accountID string) (first, last *financetypes.BankSignOff, err error) {
	const completed = `account_id = $3 AND status = 'completed' ORDER BY statement_date `
	if last, err = r.bankSignOff(ctx, tenantID, companyID, completed+`DESC LIMIT 1`, accountID); err != nil || last == nil {
		return nil, nil, err
	}
	first, err = r.bankSignOff(ctx, tenantID, companyID, completed+`LIMIT 1`, accountID)
	return first, last, err
}

// LockBankSignOff reads a sign-off of the company under a row lock, or nil.
func (r *PostgresRepository) LockBankSignOff(ctx context.Context, tenantID, companyID, id string) (*financetypes.BankSignOff, error) {
	return r.bankSignOff(ctx, tenantID, companyID, `id = $3 FOR UPDATE`, id)
}

// InsertBankSignOff records a completed sign-off. Another one of the same
// statement fails on bank_sign_offs_completed_key.
func (r *PostgresRepository) InsertBankSignOff(ctx context.Context, b *financetypes.BankSignOff) error {
	if err := r.ResolveScope(ctx, &b.TenantID, &b.CompanyID); err != nil {
		return err
	}
	outstanding, err := json.Marshal(b.Outstanding)
	if err != nil {
		return err
	}
	return r.Querier(ctx).QueryRow(ctx, `
		INSERT INTO bank_sign_offs (tenant_id, company_id, account_id, period_start, statement_date, opening_balance,
			closing_balance, statement_total, statement_lines, book_balance, outstanding_total, outstanding,
			earlier_ledger_ids, notes, status, completed_by_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb, COALESCE($13::text[], '{}'), $14, $15, NULLIF($16, ''))
		RETURNING id, completed_at`,
		b.TenantID, b.CompanyID, b.AccountID, b.PeriodStart, b.StatementDate, postgres.NumericFromFloat64(b.OpeningBalance),
		postgres.NumericFromFloat64(b.ClosingBalance), postgres.NumericFromFloat64(b.StatementTotal), b.StatementLines,
		postgres.NumericFromFloat64(b.BookBalance), postgres.NumericFromFloat64(b.OutstandingTotal), string(outstanding),
		b.EarlierLedgerIDs, b.Notes, b.Status, b.CompletedByID).Scan(&b.ID, &b.CompletedAt)
}

// MarkBankSignOffReopened takes a completed sign-off back.
func (r *PostgresRepository) MarkBankSignOffReopened(ctx context.Context, b *financetypes.BankSignOff) error {
	if err := r.ResolveScope(ctx, &b.TenantID, &b.CompanyID); err != nil {
		return err
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE bank_sign_offs
		SET status = 'reopened', reopened_at = $4, reopened_by_id = NULLIF($5, ''), reopen_reason = $6, updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND status = 'completed'`,
		b.TenantID, b.CompanyID, b.ID, b.ReopenedAt, b.ReopenedByID, b.ReopenReason)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("the sign-off is already reopened")
	}
	return nil
}

// OutstandingBankLines lists the posted lines the books have up to q.To that
// the statement does not, and the ones dated after it that the statement has.
func (r *PostgresRepository) OutstandingBankLines(ctx context.Context, tenantID, companyID string, q financetypes.OutstandingBankLinesQuery) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankLedgerLines(r.Querier(ctx).Query(ctx, bankLedgerSQL+`
		AND ((j.journal_date < $5 AND COALESCE(mb.statement_date, b.statement_date, 'infinity') > $4
			AND (j.journal_date >= $6 OR mb.id IS NOT NULL OR b.id IS NOT NULL OR l.id = ANY($7)
				OR GREATEST(j.created_at, j.posted_at) > $8::timestamptz))
		  OR (j.journal_date >= $5 AND COALESCE(mb.statement_date, b.statement_date) <= $4))
		ORDER BY 5, j.journal_number, l.id LIMIT $9`,
		tenantID, companyID, q.AccountID, q.To, q.To.AddDate(0, 0, 1), q.Start, q.EarlierLedgerIDs, q.PostedAfter, q.Limit))
}
