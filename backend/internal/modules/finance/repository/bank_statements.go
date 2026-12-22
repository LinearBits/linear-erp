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
	return scanBankStatementLines(r.Querier(ctx).Query(ctx, `SELECT `+bankStatementLineColumns+`
		FROM bank_statement_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND account_id = $3 AND statement_date BETWEEN $4 AND $5
		ORDER BY statement_date, created_at, id`, tenantID, companyID, accountID, from, to))
}

func scanBankStatementLines(rows pgx.Rows, err error) ([]financetypes.BankStatementLine, error) {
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

// DeleteUnmatchedBankStatementLines removes imported lines that are matched
// to nothing and dated after the account's last sign-off.
func (r *PostgresRepository) DeleteUnmatchedBankStatementLines(ctx context.Context, tenantID, companyID string, ids []string) (int, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return 0, err
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		DELETE FROM bank_statement_lines b
		WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.id = ANY($3) AND b.ledger_id IS NULL
		  AND NOT EXISTS (SELECT 1 FROM bank_sign_offs s
			WHERE s.tenant_id = b.tenant_id AND s.company_id = b.company_id AND s.account_id = b.account_id
			  AND s.status = 'completed' AND s.statement_date >= b.statement_date)`, tenantID, companyID, ids)
	return int(tag.RowsAffected()), err
}
