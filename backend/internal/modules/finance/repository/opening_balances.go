package repository

import (
	"context"
	"time"
)

// OpeningStockBooked is the value opening stock put on each of the given
// inventory accounts: the net of the journals that also post to the opening
// balance equity account, other than the opening balances' own.
func (r *PostgresRepository) OpeningStockBooked(ctx context.Context, tenantID, companyID, equityAccountID string, accountIDs []string) (map[string]float64, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(accountIDs))
	if equityAccountID == "" || len(accountIDs) == 0 {
		return out, nil
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT tl.account_id, COALESCE(SUM(`+ledgerSignedAmount+`), 0)::float8
		FROM transaction_ledgers tl`+postedLedgerJoin+`
		WHERE tl.tenant_id = $1::uuid AND tl.company_id = $2 AND tl.deleted_at IS NULL
		  AND tl.account_id = ANY($3::text[])
		  AND lower(COALESCE(j.reference_type, '')) NOT IN ('opening_balance', 'invoice')
		  AND EXISTS (
		      SELECT 1 FROM transaction_ledgers eq
		      WHERE eq.tenant_id = tl.tenant_id AND eq.company_id = tl.company_id
		        AND eq.journal_id = tl.journal_id AND eq.account_id = $4 AND eq.deleted_at IS NULL)
		GROUP BY tl.account_id`, tenantID, companyID, accountIDs, equityAccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var account string
		var value float64
		if err := rows.Scan(&account, &value); err != nil {
			return nil, err
		}
		out[account] = value
	}
	return out, rows.Err()
}

// JournalsDatedThrough counts the posted journals dated on or before a day,
// leaving out those that post to the opening balance equity account: opening
// stock and the opening balances themselves.
func (r *PostgresRepository) JournalsDatedThrough(ctx context.Context, tenantID, companyID, equityAccountID string, day time.Time) (int, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	var n int
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT COUNT(*) FROM journals j
		WHERE j.tenant_id = $1::uuid AND j.company_id = $2 AND j.deleted_at IS NULL
		  AND lower(j.status) IN ('posted', 'reversed') AND j.journal_date <= $3::date
		  AND NOT EXISTS (
		      SELECT 1 FROM transaction_ledgers eq
		      WHERE eq.tenant_id = j.tenant_id AND eq.company_id = j.company_id
		        AND eq.journal_id = j.id AND eq.account_id = $4 AND eq.deleted_at IS NULL)`,
		tenantID, companyID, day.Format(time.DateOnly), equityAccountID).Scan(&n)
	return n, err
}
