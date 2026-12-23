package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

// BankStatementMatches lists the ledger lines the statement lines are matched
// to. A statement line is matched while its ledger_id is set: rows left behind
// by an unmatch that only cleared it do not count.
func (r *PostgresRepository) BankStatementMatches(ctx context.Context, tenantID, companyID string, lineIDs []string) (map[string][]financetypes.BankStatementMatch, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		WITH matched AS (
			SELECT m.statement_line_id, m.ledger_id, m.is_difference
			FROM bank_statement_matches m
			JOIN bank_statement_lines b ON b.tenant_id = m.tenant_id AND b.id = m.statement_line_id AND b.ledger_id IS NOT NULL
			WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND m.statement_line_id = ANY($3)
			UNION ALL
			SELECT b.id, b.ledger_id, false
			FROM bank_statement_lines b
			WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.id = ANY($3) AND b.ledger_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM bank_statement_matches m
				WHERE m.tenant_id = b.tenant_id AND m.company_id = b.company_id AND m.statement_line_id = b.id))
		SELECT x.statement_line_id, l.id, j.id, COALESCE(j.journal_number, ''),
			(COALESCE(l.debit, 0) - COALESCE(l.credit, 0))::float8, x.is_difference
		FROM matched x
		JOIN transaction_ledgers l ON l.tenant_id = $1::uuid AND l.company_id = $2 AND l.id = x.ledger_id
		JOIN journals j ON j.id = l.journal_id AND j.tenant_id = l.tenant_id
		ORDER BY x.statement_line_id, x.is_difference, j.journal_date, j.journal_number, l.id`, tenantID, companyID, lineIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]financetypes.BankStatementMatch{}
	for rows.Next() {
		var lineID string
		var m financetypes.BankStatementMatch
		if err := rows.Scan(&lineID, &m.LedgerID, &m.JournalID, &m.JournalNumber, &m.Amount, &m.Difference); err != nil {
			return nil, err
		}
		out[lineID] = append(out[lineID], m)
	}
	return out, rows.Err()
}

// SetBankStatementMatch matches an unmatched statement line to ledger lines.
// One already matched to another statement line fails on
// bank_statement_matches_ledger_key.
func (r *PostgresRepository) SetBankStatementMatch(ctx context.Context, tenantID, companyID, lineID string, ledgerIDs []string, differenceLedgerID, userID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	q := r.Querier(ctx)
	// Rows of statement lines that are no longer matched hold nothing.
	if _, err := q.Exec(ctx, `
		DELETE FROM bank_statement_matches m
		USING bank_statement_lines b
		WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND (m.statement_line_id = $3 OR m.ledger_id = ANY($4))
		  AND b.tenant_id = m.tenant_id AND b.id = m.statement_line_id AND b.ledger_id IS NULL`,
		tenantID, companyID, lineID, ledgerIDs); err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO bank_statement_matches (tenant_id, company_id, statement_line_id, ledger_id, is_difference, created_by)
		SELECT $1::uuid, $2, $3, u.ledger_id, u.ledger_id = $5, NULLIF($6, '')
		FROM unnest($4::text[]) AS u (ledger_id)`,
		tenantID, companyID, lineID, ledgerIDs, differenceLedgerID, userID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `
		UPDATE bank_statement_lines SET ledger_id = $4, matched_at = now(), matched_by = NULLIF($5, '')
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`, tenantID, companyID, lineID, ledgerIDs[0], userID)
	return err
}

// ClearBankStatementMatch frees a statement line and its ledger lines.
func (r *PostgresRepository) ClearBankStatementMatch(ctx context.Context, tenantID, companyID, lineID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	if _, err := r.Querier(ctx).Exec(ctx, `DELETE FROM bank_statement_matches
		WHERE tenant_id = $1::uuid AND company_id = $2 AND statement_line_id = $3`, tenantID, companyID, lineID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `UPDATE bank_statement_lines SET ledger_id = NULL, matched_at = NULL, matched_by = NULL
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`, tenantID, companyID, lineID)
	return err
}

// LockBankStatementLinesOfJournal locks the statement lines matched to any of
// a journal's ledger lines.
func (r *PostgresRepository) LockBankStatementLinesOfJournal(ctx context.Context, tenantID, companyID, journalID string) ([]financetypes.BankStatementLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankStatementLines(r.Querier(ctx).Query(ctx, `SELECT `+bankStatementLineColumns+`
		FROM bank_statement_lines b
		WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.ledger_id IS NOT NULL AND (
			b.ledger_id IN (SELECT l.id FROM transaction_ledgers l
				WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.journal_id = $3)
			OR b.id IN (SELECT m.statement_line_id FROM bank_statement_matches m
				JOIN transaction_ledgers l ON l.tenant_id = m.tenant_id AND l.company_id = m.company_id AND l.id = m.ledger_id
				WHERE m.tenant_id = $1::uuid AND m.company_id = $2 AND l.journal_id = $3))
		ORDER BY b.id FOR UPDATE OF b`, tenantID, companyID, journalID))
}

// bankLedgerColumns are what a BankLedgerLine shows of ledger line l of
// journal j; the matched statement line is appended by each query.
const bankLedgerColumns = `l.id, l.account_id, j.id, COALESCE(j.journal_number, ''), j.journal_date,
		COALESCE(NULLIF(l.description, ''), NULLIF(l.notes, ''), j.description, ''),
		COALESCE(j.reference_number, ''),
		(COALESCE(l.debit, 0) - COALESCE(l.credit, 0))::float8,
		COALESCE(NULLIF(j.reference_id, ''), j.id)`

// bankLedgerSQL selects the posted ledger lines of account $3 ($1/$2 the
// tenant and company) with the statement line each is matched to.
const bankLedgerSQL = `SELECT ` + bankLedgerColumns + `, COALESCE(mb.id, b.id, '')
	FROM transaction_ledgers l
	JOIN journals j ON j.id = l.journal_id AND j.tenant_id = l.tenant_id AND j.deleted_at IS NULL
		AND lower(j.status) IN ('posted', 'reversed')
	LEFT JOIN bank_statement_lines b ON b.tenant_id = l.tenant_id AND b.ledger_id = l.id
	LEFT JOIN bank_statement_matches m ON m.tenant_id = l.tenant_id AND m.company_id = l.company_id AND m.ledger_id = l.id
	LEFT JOIN bank_statement_lines mb ON mb.tenant_id = m.tenant_id AND mb.id = m.statement_line_id AND mb.ledger_id IS NOT NULL
	WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.account_id = $3 AND l.deleted_at IS NULL`

func scanBankLedgerLines(rows pgx.Rows, err error) ([]financetypes.BankLedgerLine, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.BankLedgerLine
	for rows.Next() {
		var l financetypes.BankLedgerLine
		if err := rows.Scan(&l.LedgerID, &l.AccountID, &l.JournalID, &l.JournalNumber, &l.Date, &l.Description,
			&l.Reference, &l.Amount, &l.DocumentID, &l.MatchedLineID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// BankLedgerLines lists posted ledger lines on an account across the calendar
// dates [from, to].
func (r *PostgresRepository) BankLedgerLines(ctx context.Context, tenantID, companyID, accountID string, from, to time.Time) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankLedgerLines(r.Querier(ctx).Query(ctx, bankLedgerSQL+`
		AND j.journal_date >= $4 AND j.journal_date < $5
		ORDER BY 5, j.journal_number, l.id`, tenantID, companyID, accountID, from, to.AddDate(0, 0, 1)))
}

// BankLedgerLinesByID returns those of ledgerIDs that are posted lines on the
// account.
func (r *PostgresRepository) BankLedgerLinesByID(ctx context.Context, tenantID, companyID, accountID string, ledgerIDs []string) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankLedgerLines(r.Querier(ctx).Query(ctx, bankLedgerSQL+` AND l.id = ANY($4) ORDER BY 5, j.journal_number, l.id`,
		tenantID, companyID, accountID, ledgerIDs))
}

// BankLedgerLinesOfJournal are the lines a journal posted on the account.
func (r *PostgresRepository) BankLedgerLinesOfJournal(ctx context.Context, tenantID, companyID, accountID, journalID string) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankLedgerLines(r.Querier(ctx).Query(ctx, bankLedgerSQL+` AND l.journal_id = $4 ORDER BY l.id`,
		tenantID, companyID, accountID, journalID))
}

// UnmatchedBankLedgerLinesBefore lists the newest unmatched lines dated before
// a day, oldest first.
func (r *PostgresRepository) UnmatchedBankLedgerLinesBefore(ctx context.Context, tenantID, companyID, accountID string, before time.Time, limit int) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankLedgerLines(r.Querier(ctx).Query(ctx, `SELECT * FROM (`+bankLedgerSQL+`
		AND j.journal_date < $4 AND mb.id IS NULL AND b.id IS NULL
		ORDER BY j.journal_date DESC, j.journal_number DESC, l.id LIMIT $5) x (ledger_id, account_id, journal_id, journal_number,
			journal_date, description, reference, amount, document_id, matched_line_id)
		ORDER BY journal_date, journal_number, ledger_id`, tenantID, companyID, accountID, before, limit))
}

// unsettledCardSQL selects the posted lines on the company's ($1/$2) card
// clearing accounts that no payout has settled. The lines a payout itself
// posts there are left out, reversed or not.
const unsettledCardSQL = `SELECT ` + bankLedgerColumns + `, ''
	FROM transaction_ledgers l
	JOIN journals j ON j.id = l.journal_id AND j.tenant_id = l.tenant_id AND j.deleted_at IS NULL
		AND lower(j.status) IN ('posted', 'reversed')
	JOIN chart_of_accounts a ON a.tenant_id = l.tenant_id AND a.company_id = l.company_id AND a.id = l.account_id
		AND lower(btrim(a.account_subtype)) = 'card_clearing'
	WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.deleted_at IS NULL
	  AND NOT EXISTS (SELECT 1 FROM card_settlement_lines s
		WHERE s.tenant_id = l.tenant_id AND s.company_id = l.company_id AND s.ledger_id = l.id)
	  AND NOT EXISTS (SELECT 1 FROM fund_transfers f
		WHERE j.reference_type = 'fund_transfer' AND f.tenant_id = l.tenant_id AND f.company_id = l.company_id
		  AND f.id = j.reference_id AND f.kind = 'card_settlement')`

// UnsettledCardLines lists the oldest limit card clearing lines dated in
// [from, to] that no payout has settled.
func (r *PostgresRepository) UnsettledCardLines(ctx context.Context, tenantID, companyID string, from, to time.Time, limit int) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankLedgerLines(r.Querier(ctx).Query(ctx, unsettledCardSQL+`
		AND j.journal_date >= $3 AND j.journal_date < $4
		ORDER BY 5, j.journal_number, l.id LIMIT $5`, tenantID, companyID, from, to.AddDate(0, 0, 1), limit))
}

// UnsettledCardLinesByID returns those of ledgerIDs that no payout has settled.
func (r *PostgresRepository) UnsettledCardLinesByID(ctx context.Context, tenantID, companyID string, ledgerIDs []string) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return scanBankLedgerLines(r.Querier(ctx).Query(ctx, unsettledCardSQL+` AND l.id = ANY($3)`, tenantID, companyID, ledgerIDs))
}

// InsertCardSettlementLines records what a payout settled. A line another
// payout took fails on card_settlement_lines_ledger_key.
func (r *PostgresRepository) InsertCardSettlementLines(ctx context.Context, tenantID, companyID, transferID string, ledgerIDs []string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO card_settlement_lines (tenant_id, company_id, transfer_id, ledger_id)
		SELECT $1::uuid, $2, $3, unnest($4::text[])`, tenantID, companyID, transferID, ledgerIDs)
	return err
}

// CardSettlementLines are the ledger lines a payout settled.
func (r *PostgresRepository) CardSettlementLines(ctx context.Context, tenantID, companyID, transferID string) ([]string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	var ids []string
	err := r.Querier(ctx).QueryRow(ctx, `SELECT COALESCE(array_agg(ledger_id), '{}') FROM card_settlement_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND transfer_id = $3`, tenantID, companyID, transferID).Scan(&ids)
	return ids, err
}

// DeleteCardSettlementLines frees what a voided payout had settled.
func (r *PostgresRepository) DeleteCardSettlementLines(ctx context.Context, tenantID, companyID, transferID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `DELETE FROM card_settlement_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND transfer_id = $3`, tenantID, companyID, transferID)
	return err
}
