package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// PostingAccount is the active account the company's posting profile maps
// symbol to, or "" when it maps none (or the account is inactive).
func (r *PostgresRepository) PostingAccount(ctx context.Context, tenantID, companyID, symbol string) (string, error) {
	accounts, err := r.ActivePostingAccounts(ctx, tenantID, companyID, []string{symbol})
	return accounts[symbol], err
}

// ActivePostingAccounts is PostingAccount for several symbols: symbol →
// account id, without the symbols that map to none.
func (r *PostgresRepository) ActivePostingAccounts(ctx context.Context, tenantID, companyID string, symbols []string) (map[string]string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT p.symbol, a.id FROM posting_accounts p
		JOIN chart_of_accounts a ON a.id = p.account_id AND a.deleted_at IS NULL AND a.is_active
		WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.symbol = ANY($3)`,
		tenantID, companyID, symbols)
	return scanPostingAccounts(rows, err)
}

// PostingAccounts is the company's posting profile: symbol → account id.
func (r *PostgresRepository) PostingAccounts(ctx context.Context, tenantID, companyID string) (map[string]string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT symbol, account_id FROM posting_accounts WHERE tenant_id = $1::uuid AND company_id = $2`,
		tenantID, companyID)
	return scanPostingAccounts(rows, err)
}

func scanPostingAccounts(rows pgx.Rows, err error) (map[string]string, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var symbol, accountID string
		if err := rows.Scan(&symbol, &accountID); err != nil {
			return nil, err
		}
		out[symbol] = accountID
	}
	return out, rows.Err()
}

// SetPostingAccount maps symbol to accountID in the company's posting profile.
func (r *PostgresRepository) SetPostingAccount(ctx context.Context, tenantID, companyID, symbol, accountID, userID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO posting_accounts (tenant_id, company_id, symbol, account_id, updated_by)
		VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''))
		ON CONFLICT (tenant_id, company_id, symbol)
		DO UPDATE SET account_id = EXCLUDED.account_id, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		tenantID, companyID, symbol, accountID, userID)
	return err
}
