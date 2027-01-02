package repository

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// Rank the two lists before grouping open items by amount. Filters affect
// display positions only. Offsets include the same earlier lines as the page.
const bankReviewSQL = `
WITH ledger_rows (id, account_id, journal_id, number, day, description, reference, amount, document_id, match_id) AS (
	(` + bankLedgerSQL + ` AND j.journal_date < $4 AND mb.id IS NULL AND b.id IS NULL
	 ORDER BY j.journal_date DESC, j.journal_number DESC, l.id LIMIT $6)
	UNION ALL
	` + bankLedgerSQL + ` AND j.journal_date >= $4 AND j.journal_date < $5
), ledger AS (
	SELECT id, day, number, reference, amount, match_id <> '' AS matched,
		match_id = '' AND document_id <> '' AND count(*) OVER doc > 1
			AND sum(round(amount::numeric, $7)) OVER doc = 0 AS cancelled,
		(NOT $8 OR match_id = '') AND ($9::text = '' OR
			strpos(lower(number), $9) > 0 OR strpos(lower(description), $9) > 0 OR
			strpos(lower(reference), $9) > 0 OR strpos(abs(amount)::text, $9) > 0) AS visible
	FROM ledger_rows
	WINDOW doc AS (PARTITION BY document_id, match_id = '')
), statement AS (
	SELECT s.id, s.statement_date, s.created_at, s.reference, s.amount, s.ledger_id IS NOT NULL AS matched,
		CASE WHEN $10 AND s.ledger_id IS NULL THEN s.description ELSE '' END AS description,
		($11::text <> 'matched' OR s.ledger_id IS NOT NULL)
		AND ($11 <> 'unmatched' OR s.ledger_id IS NULL)
		AND ($12::text = '' OR strpos(lower(s.description), $12) > 0 OR strpos(lower(s.reference), $12) > 0
			OR strpos(to_char(s.statement_date, 'YYYY-MM-DD'), $12) > 0
			OR strpos(round(s.amount, $7)::text, $12) > 0
			OR (s.ledger_id IS NOT NULL AND EXISTS (
				SELECT 1 FROM erp.transaction_ledgers t
				JOIN erp.journals j ON j.tenant_id = t.tenant_id AND j.company_id = t.company_id AND j.id = t.journal_id
				WHERE t.tenant_id = s.tenant_id AND t.company_id = s.company_id
					AND (t.id = s.ledger_id OR t.id IN (
						SELECT m.ledger_id FROM erp.bank_statement_matches m
						WHERE m.tenant_id = s.tenant_id AND m.company_id = s.company_id AND m.statement_line_id = s.id))
					AND strpos(lower(j.journal_number), $12) > 0))) AS visible
	FROM erp.bank_statement_lines s
	WHERE NOT $8 AND s.tenant_id = $1::uuid AND s.company_id = $2 AND s.account_id = $3
		AND s.statement_date >= $4 AND s.statement_date < $5
), ranked AS (
	SELECT id, day, reference, '' AS description, amount, matched, cancelled, true AS is_ledger,
		day < $4 AS earlier,
		CASE WHEN visible THEN row_number() OVER (
			PARTITION BY visible, (day < $4 AND NOT $8) ORDER BY day, number, id) ELSE 0 END AS position,
		row_number() OVER (ORDER BY day, number, id) AS seq
	FROM ledger
	UNION ALL
	SELECT id, statement_date, reference, description, amount, matched, false, false, false,
		CASE WHEN visible THEN row_number() OVER (
			PARTITION BY visible ORDER BY statement_date, created_at, id) ELSE 0 END,
		row_number() OVER (ORDER BY statement_date, created_at, id)
	FROM statement
)
SELECT id, day, reference, description, amount, matched, cancelled, is_ledger, earlier, position,
	bool_or(NOT is_ledger AND NOT matched) OVER amount_group,
	bool_or(is_ledger AND NOT matched AND NOT cancelled) OVER amount_group
FROM ranked
WINDOW amount_group AS (PARTITION BY round(amount::numeric, $7))
ORDER BY round(amount::numeric, $7), day, is_ledger DESC, seq`

// WalkBankReview streams the keys used to pair lines. Full statement, journal
// and match details are loaded only for the requested page.
func (r *PostgresRepository) WalkBankReview(
	ctx context.Context, tenantID, companyID string, q types.BankReviewQuery,
	visit func(types.BankReviewLine) error,
) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	rows, err := r.Querier(ctx).Query(ctx, bankReviewSQL,
		tenantID, companyID, q.AccountID, q.FromDate, q.ToDate.AddDate(0, 0, 1), q.EarlierLimit, q.Decimals,
		q.OpenOnly, q.LedgerSearch, q.HasRules, q.StatementFilter, q.StatementSearch)
	if err != nil {
		return fmt.Errorf("query bank review: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var line types.BankReviewLine
		if err := rows.Scan(&line.ID, &line.Date, &line.Reference, &line.Description, &line.Amount,
			&line.Matched, &line.Offset, &line.Ledger, &line.Earlier, &line.Position,
			&line.HasStatement, &line.HasLedger); err != nil {
			return fmt.Errorf("scan bank review: %w", err)
		}
		if err := visit(line); err != nil {
			return err
		}
	}
	return rows.Err()
}

// BankStatementLinesByID loads one account's page in stable statement order.
func (r *PostgresRepository) BankStatementLinesByID(
	ctx context.Context, tenantID, companyID, accountID string, ids []string,
) ([]types.BankStatementLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankStatementLines(r.Querier(ctx).Query(ctx, `SELECT `+bankStatementLineColumns+`
		FROM erp.bank_statement_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND account_id = $3 AND id = ANY($4)
		ORDER BY statement_date, created_at, id LIMIT $5`, tenantID, companyID, accountID, ids, len(ids)))
}
