package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
)

const bankStatementInsertBatchSize = 500

// InsertBankStatementLines adds the lines of a statement not imported before
// (same account and line hash) and returns how many were added.
func (r *PostgresRepository) InsertBankStatementLines(ctx context.Context, tenantID, companyID string, lines []financetypes.BankStatementLine) (int, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	added := 0
	for start := 0; start < len(lines); start += bankStatementInsertBatchSize {
		end := start + bankStatementInsertBatchSize
		if end > len(lines) {
			end = len(lines)
		}
		var query strings.Builder
		query.WriteString(`INSERT INTO bank_statement_lines (tenant_id, company_id, account_id, statement_date, description, reference, amount, line_hash, created_by) VALUES `)
		args := make([]any, 0, 2+(end-start)*7)
		args = append(args, tenantID, companyID)
		for i := start; i < end; i++ {
			if i > start {
				query.WriteByte(',')
			}
			l := lines[i]
			valuePos := len(args) + 1
			fmt.Fprintf(&query, "($1::uuid, $2, $%d, $%d, $%d, $%d, $%d, $%d, NULLIF($%d, ''))",
				valuePos, valuePos+1, valuePos+2, valuePos+3, valuePos+4, valuePos+5, valuePos+6)
			args = append(args, l.AccountID, l.StatementDate, l.Description, l.Reference,
				postgres.NumericFromFloat64(l.Amount), l.LineHash, l.CreatedBy)
		}
		query.WriteString(` ON CONFLICT (tenant_id, company_id, account_id, line_hash) DO NOTHING`)
		tag, err := r.Querier(ctx).Exec(ctx, query.String(), args...)
		if err != nil {
			return added, err
		}
		added += int(tag.RowsAffected())
	}
	return added, nil
}

const bankStatementLineColumns = `id, account_id, statement_date, description, reference, amount::float8,
	COALESCE(ledger_id, ''), matched_at, COALESCE(matched_by, '')`

func scanBankStatementLine(row pgx.Row, l *financetypes.BankStatementLine) error {
	return row.Scan(&l.ID, &l.AccountID, &l.StatementDate, &l.Description, &l.Reference, &l.Amount,
		&l.LedgerID, &l.MatchedAt, &l.MatchedBy)
}

// BankStatementLines lists an account's statement lines dated in [from, to].
func (r *PostgresRepository) BankStatementLines(ctx context.Context, tenantID, companyID, accountID string, from, to time.Time) ([]financetypes.BankStatementLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `SELECT `+bankStatementLineColumns+`
		FROM bank_statement_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND account_id = $3 AND statement_date BETWEEN $4 AND $5
		ORDER BY statement_date, created_at, id`, tenantID, companyID, accountID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.BankStatementLine
	for rows.Next() {
		var l financetypes.BankStatementLine
		if err := scanBankStatementLine(rows, &l); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LockBankStatementLine returns a statement line locked for update, or nil.
func (r *PostgresRepository) LockBankStatementLine(ctx context.Context, tenantID, companyID, id string) (*financetypes.BankStatementLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	var l financetypes.BankStatementLine
	err := scanBankStatementLine(r.Querier(ctx).QueryRow(ctx, `SELECT `+bankStatementLineColumns+`
		FROM bank_statement_lines WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 FOR UPDATE`,
		tenantID, companyID, id), &l)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &l, err
}

// SetBankStatementMatch matches a statement line to a ledger line, or clears
// the match when ledgerID is empty.
func (r *PostgresRepository) SetBankStatementMatch(ctx context.Context, tenantID, companyID, id, ledgerID, userID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE bank_statement_lines
		SET ledger_id = NULLIF($4, ''),
		    matched_at = CASE WHEN $4 = '' THEN NULL ELSE now() END,
		    matched_by = CASE WHEN $4 = '' THEN NULL ELSE NULLIF($5, '') END
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`, tenantID, companyID, id, ledgerID, userID)
	return err
}

// ClearBankStatementMatchesOfJournal unmatches the statement lines matched to
// a journal's ledger lines (the journal was voided).
func (r *PostgresRepository) ClearBankStatementMatchesOfJournal(ctx context.Context, tenantID, companyID, journalID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE bank_statement_lines b
		SET ledger_id = NULL, matched_at = NULL, matched_by = NULL
		FROM transaction_ledgers l
		WHERE b.tenant_id = $1::uuid AND b.company_id = $2
		  AND l.tenant_id = b.tenant_id AND l.id = b.ledger_id AND l.journal_id = $3`, tenantID, companyID, journalID)
	return err
}

// bankLedgerSQL selects the posted ledger lines of account $3 ($1/$2 the
// tenant and company) with the statement line each is matched to.
const bankLedgerSQL = `SELECT l.id, l.account_id, j.id, COALESCE(j.journal_number, ''),
		j.journal_date,
		COALESCE(NULLIF(l.description, ''), NULLIF(l.notes, ''), j.description, ''),
		COALESCE(j.reference_number, ''),
		(COALESCE(l.debit, 0) - COALESCE(l.credit, 0))::float8,
		COALESCE(b.id, '')
	FROM transaction_ledgers l
	JOIN journals j ON j.id = l.journal_id AND j.tenant_id = l.tenant_id AND j.deleted_at IS NULL
		AND lower(j.status) IN ('posted', 'reversed')
	LEFT JOIN bank_statement_lines b ON b.tenant_id = l.tenant_id AND b.ledger_id = l.id
	WHERE l.tenant_id = $1::uuid AND l.company_id = $2 AND l.account_id = $3 AND l.deleted_at IS NULL`

func scanBankLedgerLines(rows pgx.Rows) ([]financetypes.BankLedgerLine, error) {
	defer rows.Close()
	var out []financetypes.BankLedgerLine
	for rows.Next() {
		var l financetypes.BankLedgerLine
		if err := rows.Scan(&l.LedgerID, &l.AccountID, &l.JournalID, &l.JournalNumber, &l.Date, &l.Description,
			&l.Reference, &l.Amount, &l.MatchedLineID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// BankLedgerLines lists posted ledger lines on a bank or cash account across
// the calendar dates [from, to].
func (r *PostgresRepository) BankLedgerLines(ctx context.Context, tenantID, companyID, accountID string, from, to time.Time) ([]financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, bankLedgerSQL+`
		AND j.journal_date >= $4 AND j.journal_date < $5
		ORDER BY 5, j.journal_number, l.id`, tenantID, companyID, accountID, from, to.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	return scanBankLedgerLines(rows)
}

// BankLedgerLine returns one posted ledger line on the account, or nil.
func (r *PostgresRepository) BankLedgerLine(ctx context.Context, tenantID, companyID, accountID, ledgerID string) (*financetypes.BankLedgerLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, bankLedgerSQL+` AND l.id = $4`, tenantID, companyID, accountID, ledgerID)
	if err != nil {
		return nil, err
	}
	lines, err := scanBankLedgerLines(rows)
	if err != nil || len(lines) == 0 {
		return nil, err
	}
	return &lines[0], nil
}
