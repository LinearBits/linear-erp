package repository

import (
	"context"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// ActiveBankRules lists the rules that apply to an account's statement lines
// and whose target account is still active, oldest first.
func (r *PostgresRepository) ActiveBankRules(ctx context.Context, tenantID, companyID, accountID string) ([]financetypes.BankRule, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT b.id, b.name, b.match_text, b.direction, b.target_account_id, btrim(COALESCE(a.account_code, '') || ' ' || COALESCE(a.account_name, '')), b.note
		FROM bank_rules b
		JOIN chart_of_accounts a ON a.tenant_id = b.tenant_id AND a.company_id = b.company_id AND a.id = b.target_account_id
			AND a.is_active AND a.deleted_at IS NULL
		WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.is_active AND b.deleted_at IS NULL
		  AND (b.account_id IS NULL OR b.account_id = $3)
		ORDER BY b.created_at, b.id`, tenantID, companyID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.BankRule
	for rows.Next() {
		var b financetypes.BankRule
		if err := rows.Scan(&b.ID, &b.Name, &b.MatchText, &b.Direction, &b.TargetAccountID, &b.TargetLabel, &b.Note); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}
