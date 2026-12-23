package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// postedLedgerJoin restricts transaction_ledgers rows (alias tl) to lines of
// journals that reached the ledger. Draft and void journals also carry lines
// (written with the journal's status) and must not reach balances or
// statements; "reversed" journals stay because their reversal is posted too.
const postedLedgerJoin = ` JOIN journals j ON j.id = tl.journal_id AND j.tenant_id = tl.tenant_id AND j.deleted_at IS NULL
	AND lower(j.status) IN ('posted', 'reversed')`

// ledgerSignedAmount is a line's debit-minus-credit value.
const ledgerSignedAmount = `COALESCE(tl.debit, 0) - COALESCE(tl.credit, 0)`

// ledgerPostingDate is the accounting date of a line: its journal's date,
// falling back to when it was posted/written.
const ledgerPostingDate = `j.journal_date`

func (r *PostgresRepository) GetAccountBalance(
	ctx context.Context,
	tenantID, companyID, accountID string,
) (*AccountBalance, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.get_account_balance.resolve_scope_failed", "finance.repository.PostgresRepository.GetAccountBalance", "resolve_scope", err)
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db.GetAccountBalance")
	span.SetAttributes(
		attribute.String("db.entity", "Account"),
		attribute.String("db.operation", "GetAccountBalance"),
	)
	defer span.End()
	var out AccountBalance
	err := r.Querier(ctx).QueryRow(ctx, `
SELECT coa.account_code, coa.account_name,
       COALESCE(sum(pl.debit), 0) AS debit,
       COALESCE(sum(pl.credit), 0) AS credit
FROM chart_of_accounts coa
LEFT JOIN (
	SELECT tl.account_id, tl.debit, tl.credit
	FROM transaction_ledgers tl`+postedLedgerJoin+`
	WHERE tl.tenant_id = $1 AND tl.company_id = $2 AND tl.account_id = $3 AND tl.deleted_at IS NULL
) pl ON pl.account_id = coa.id
WHERE coa.tenant_id = $1 AND coa.company_id = $2 AND coa.id = $3 AND coa.deleted_at IS NULL
GROUP BY coa.account_code, coa.account_name
`, tenantID, companyID, accountID).Scan(&out.AccountCode, &out.AccountName, &out.Debit, &out.Credit)
	if err != nil {
		logFinanceRepoInfra(ctx, "db.finance.get_account_balance.query_failed", "finance.repository.PostgresRepository.GetAccountBalance", "query", err)
		return nil, err
	}
	out.Balance = out.Debit - out.Credit
	return &out, nil
}

func (r *PostgresRepository) GetAccountBalancesByLedger(
	ctx context.Context,
	tenantID, companyID string,
) (map[string]float64, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.get_ledger_balances.resolve_scope_failed", "finance.repository.PostgresRepository.GetAccountBalancesByLedger", "resolve_scope", err)
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db.GetAccountBalancesByLedger")
	span.SetAttributes(
		attribute.String("db.entity", "TransactionLedger"),
		attribute.String("db.operation", "GetAccountBalancesByLedger"),
	)
	defer span.End()
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT tl.account_id, SUM(`+ledgerSignedAmount+`) AS balance
		FROM transaction_ledgers tl`+postedLedgerJoin+`
		WHERE tl.tenant_id = $1 AND tl.company_id = $2 AND tl.deleted_at IS NULL AND tl.account_id IS NOT NULL AND tl.account_id != ''
		GROUP BY tl.account_id
	`, tenantID, companyID)
	if err != nil {
		logFinanceRepoInfra(ctx, "db.finance.get_ledger_balances.query_failed", "finance.repository.PostgresRepository.GetAccountBalancesByLedger", "query", err)
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]float64)
	for rows.Next() {
		var id string
		var bal float64
		if err := rows.Scan(&id, &bal); err != nil {
			logFinanceRepoInfra(ctx, "db.finance.get_ledger_balances.query_failed", "finance.repository.PostgresRepository.GetAccountBalancesByLedger", "query", err)
			return nil, err
		}
		out[id] = bal
	}
	if err := rows.Err(); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.get_ledger_balances.rows_err", "finance.repository.PostgresRepository.GetAccountBalancesByLedger", "rows_err", err)
		return out, err
	}
	return out, nil
}

// AggregateLedgers executes a single GROUP BY query on transaction_ledgers,
// returning SUM(debit) and SUM(credit) per account_id. An optional date range
// (dateFrom / dateTo as RFC3339 or date strings) is pushed into the WHERE clause
// so no rows are transferred to Go for aggregation (G018 fix).
func (r *PostgresRepository) AggregateLedgers(
	ctx context.Context,
	tenantID, companyID, dateFrom, dateTo string,
) ([]LedgerAggregateRow, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.aggregate_ledgers.resolve_scope_failed", "finance.repository.PostgresRepository.AggregateLedgers", "resolve_scope", err)
		return nil, err
	}
	ctx, span := observability.StartSpan(ctx, "db.AggregateLedgers")
	span.SetAttributes(
		attribute.String("db.entity", "TransactionLedger"),
		attribute.String("db.operation", "AggregateLedgers"),
	)
	defer span.End()

	args := []any{tenantID, companyID}
	dateFilter, args, err := ledgerWindowFilter(args, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}

	// account_id/debit/credit are the ledger line's typed columns; the JOIN
	// to chart_of_accounts brings the account metadata in the same query.
	q := fmt.Sprintf(`
		SELECT
			COALESCE(tl.account_id, '') AS account_id,
			COALESCE(ca.account_code, '') AS account_code,
			COALESCE(ca.account_name, '') AS account_name,
			lower(COALESCE(ca.account_type, '')) AS account_type,
			lower(COALESCE(ca.account_subtype, '')) AS account_subtype,
			COALESCE(SUM(tl.debit), 0)   AS debit,
			COALESCE(SUM(tl.credit), 0)  AS credit
		FROM transaction_ledgers tl`+postedLedgerJoin+`
		LEFT JOIN chart_of_accounts ca ON ca.id = tl.account_id AND ca.tenant_id = tl.tenant_id
		WHERE tl.tenant_id = $1 AND tl.company_id = $2 AND tl.deleted_at IS NULL%s
		GROUP BY 1, 2, 3, 4, 5
	`, dateFilter)

	rows, err := r.Querier(ctx).Query(ctx, q, args...)
	if err != nil {
		logFinanceRepoInfra(ctx, "db.finance.aggregate_ledgers.query_failed", "finance.repository.PostgresRepository.AggregateLedgers", "query", err)
		return nil, err
	}
	defer rows.Close()

	var out []LedgerAggregateRow
	for rows.Next() {
		var row LedgerAggregateRow
		if err := rows.Scan(&row.AccountID, &row.AccountCode, &row.AccountName, &row.AccountType, &row.AccountSubtype, &row.Debit, &row.Credit); err != nil {
			logFinanceRepoInfra(ctx, "db.finance.aggregate_ledgers.query_failed", "finance.repository.PostgresRepository.AggregateLedgers", "query", err)
			return nil, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		logFinanceRepoInfra(ctx, "db.finance.aggregate_ledgers.rows_err", "finance.repository.PostgresRepository.AggregateLedgers", "rows_err", err)
		return out, err
	}
	return out, nil
}

// ledgerWindowFilter appends the report window's bounds to args and returns
// the matching WHERE fragment. Periods are selected on the journal's
// accounting date, not on when the line row was inserted (back-dated and
// late-posted entries).
func ledgerWindowFilter(args []any, dateFrom, dateTo string) (string, []any, error) {
	from, err := dateOnlyBound(dateFrom)
	if err != nil {
		return "", nil, fmt.Errorf("date_from: %w", err)
	}
	to, err := dateOnlyBound(dateTo)
	if err != nil {
		return "", nil, fmt.Errorf("date_to: %w", err)
	}
	if from != "" && to != "" && to < from {
		return "", nil, apperr.Validation("date_to must be on or after date_from")
	}
	filter := ""
	if from != "" {
		args = append(args, from)
		filter += fmt.Sprintf(" AND %s >= $%d::date", ledgerPostingDate, len(args))
	}
	if to != "" {
		args = append(args, to)
		filter += fmt.Sprintf(" AND %s < ($%d::date + 1)", ledgerPostingDate, len(args))
	}
	return filter, args, nil
}

// AggregateLedgerSources sums the posted lines of the given accounts over the
// window per account and source document kind: the journal's reference type,
// or for an invoice journal the invoice's type ("sales", "credit_note",
// "purchase", "purchase_credit_note"). It covers exactly the lines
// AggregateLedgers sums for those accounts. The journals of customer deposits
// and their refunds are of the kind "deposit". An expense's or a deposit's
// journal is the only record of what its tax was charged on, so that cost
// (below zero for a deposit taken) comes along. One refund can give back several
// deposits, taxed or not, in one journal: their uses say which part was taxed.
func (r *PostgresRepository) AggregateLedgerSources(
	ctx context.Context,
	tenantID, companyID, dateFrom, dateTo string,
	accountIDs []string,
) ([]LedgerSourceRow, error) {
	ctx = r.ReadCtx(ctx)
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	if len(accountIDs) == 0 {
		return nil, nil
	}
	args := []any{tenantID, companyID, accountIDs}
	dateFilter, args, err := ledgerWindowFilter(args, dateFrom, dateTo)
	if err != nil {
		return nil, err
	}
	q := fmt.Sprintf(`
		SELECT tl.account_id,
			CASE WHEN lower(COALESCE(j.reference_type, '')) = 'invoice' AND i.invoice_type IS NOT NULL
				THEN i.invoice_type WHEN p.id IS NOT NULL THEN 'deposit'
				ELSE lower(COALESCE(j.reference_type, '')) END AS source,
			COALESCE(SUM(tl.debit), 0), COALESCE(SUM(tl.credit), 0),
			COALESCE(SUM(CASE WHEN p.payment_type = 'deposit_refund' THEN (tl.debit - tl.credit) * (
				SELECT SUM(u.amount - u.tax_amount) / SUM(u.tax_amount) FROM deposit_uses u
				WHERE u.tenant_id = p.tenant_id AND u.company_id = p.company_id AND u.refund_id = p.id AND u.tax_amount > 0)
			WHEN lower(j.reference_type) = 'expense' OR p.id IS NOT NULL THEN (
				SELECT SUM(o.debit - o.credit) FROM transaction_ledgers o
				WHERE o.tenant_id = tl.tenant_id AND o.journal_id = tl.journal_id AND o.id <> tl.id AND o.deleted_at IS NULL
				  AND (o.debit > 0) = (tl.debit > 0)) END), 0)
		FROM transaction_ledgers tl`+postedLedgerJoin+`
		LEFT JOIN invoices i ON i.id = j.reference_id AND i.tenant_id = j.tenant_id AND lower(COALESCE(j.reference_type, '')) = 'invoice'
		LEFT JOIN payments p ON p.id = j.reference_id AND p.tenant_id = j.tenant_id AND lower(COALESCE(j.reference_type, '')) = 'payment'
			AND p.payment_type IN ('customer_deposit', 'deposit_refund')
		WHERE tl.tenant_id = $1 AND tl.company_id = $2 AND tl.deleted_at IS NULL AND tl.account_id = ANY($3::text[])%s
		GROUP BY 1, 2
	`, dateFilter)
	rows, err := r.Querier(ctx).Query(ctx, q, args...)
	if err != nil {
		logFinanceRepoInfra(ctx, "db.finance.aggregate_ledger_sources.query_failed", "finance.repository.PostgresRepository.AggregateLedgerSources", "query", err)
		return nil, err
	}
	defer rows.Close()
	var out []LedgerSourceRow
	for rows.Next() {
		var row LedgerSourceRow
		if err := rows.Scan(&row.AccountID, &row.Source, &row.Debit, &row.Credit, &row.Cost); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// dateOnlyBound reduces a valid report bound to its accounting date.
func dateOnlyBound(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	if date, err := time.Parse(time.DateOnly, v); err == nil {
		return date.Format(time.DateOnly), nil
	}
	if instant, err := time.Parse(time.RFC3339, v); err == nil {
		return instant.Format(time.DateOnly), nil
	}
	return "", apperr.Validation("date must be a valid date or RFC3339 timestamp")
}
