package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	financetypes "github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Revenue schedules of deferred sales invoices (revenue_schedule_lines): one
// line per month of the service period, recognised by the revenue
// recognition job; credit note lines take a month down.

const revenueScheduleColumns = `id, tenant_id::text, company_id, invoice_id, source_type, source_id, line_no,
	period_start, period_end, recognition_date, amount::float8, revenue_account_id, deferred_account_id,
	status, COALESCE(journal_id, ''), recognized_at, COALESCE(reversal_journal_id, '')`

// InsertRevenueScheduleLines saves new pending lines. A line its source
// already has (same line number) is left as it is, so building a schedule
// again adds nothing.
func (r *PostgresRepository) InsertRevenueScheduleLines(ctx context.Context, lines []financetypes.RevenueScheduleLine) (int, error) {
	inserted := 0
	for i := range lines {
		l := &lines[i]
		if err := r.ResolveScope(ctx, &l.TenantID, &l.CompanyID); err != nil {
			return inserted, err
		}
		tag, err := r.Querier(ctx).Exec(ctx, `
			INSERT INTO revenue_schedule_lines (
				tenant_id, company_id, invoice_id, source_type, source_id, line_no,
				period_start, period_end, recognition_date, amount, revenue_account_id, deferred_account_id, status)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'pending')
			ON CONFLICT (tenant_id, company_id, source_type, source_id, line_no) DO NOTHING`,
			l.TenantID, l.CompanyID, l.InvoiceID, l.SourceType, l.SourceID, l.LineNo,
			l.PeriodStart, l.PeriodEnd, l.RecognitionDate, postgres.NumericFromFloat64(l.Amount),
			l.RevenueAccountID, l.DeferredAccountID)
		if err != nil {
			return inserted, err
		}
		inserted += int(tag.RowsAffected())
	}
	return inserted, nil
}

// RevenueScheduleLinesOfInvoice returns every line of a deferred invoice's
// schedule (its own and its credit notes'), in recognition order, locked
// for the caller's transaction when lock is set.
func (r *PostgresRepository) RevenueScheduleLinesOfInvoice(ctx context.Context, tenantID, companyID, invoiceID string, lock bool) ([]financetypes.RevenueScheduleLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	sql := `SELECT ` + revenueScheduleColumns + ` FROM revenue_schedule_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3
		ORDER BY recognition_date, source_type DESC, source_id, line_no`
	if lock {
		sql += ` FOR UPDATE`
	}
	return r.scanRevenueScheduleLines(ctx, sql, tenantID, companyID, invoiceID)
}

// RevenueScheduleLinesOfSource returns the lines one document (an invoice
// or a credit note) added, locked when lock is set.
func (r *PostgresRepository) RevenueScheduleLinesOfSource(ctx context.Context, tenantID, companyID, sourceType, sourceID string, lock bool) ([]financetypes.RevenueScheduleLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	sql := `SELECT ` + revenueScheduleColumns + ` FROM revenue_schedule_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND source_type = $3 AND source_id = $4
		ORDER BY recognition_date, line_no`
	if lock {
		sql += ` FOR UPDATE`
	}
	return r.scanRevenueScheduleLines(ctx, sql, tenantID, companyID, sourceType, sourceID)
}

// RevenueScheduleLinesOfInvoices returns the schedules of the given invoices
// in recognition order.
func (r *PostgresRepository) RevenueScheduleLinesOfInvoices(ctx context.Context, tenantID, companyID string, invoiceIDs []string) ([]financetypes.RevenueScheduleLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return r.scanRevenueScheduleLines(ctx, `SELECT `+revenueScheduleColumns+` FROM revenue_schedule_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = ANY($3::text[])
		ORDER BY recognition_date, invoice_id, source_type DESC, source_id, line_no`,
		tenantID, companyID, invoiceIDs)
}

// RevenueScheduleLinesFrom returns the company's lines recognised on or
// after from, in recognition order, at most limit.
func (r *PostgresRepository) RevenueScheduleLinesFrom(ctx context.Context, tenantID, companyID string, from time.Time, limit int) ([]financetypes.RevenueScheduleLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	return r.scanRevenueScheduleLines(ctx, `SELECT `+revenueScheduleColumns+` FROM revenue_schedule_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND recognition_date >= $3::date
		ORDER BY recognition_date, invoice_id, source_type DESC, source_id, line_no
		LIMIT $4`,
		tenantID, companyID, from, limit)
}

// RevenueScheduleTotals sums the company's lines by status, over every
// line or, when invoiceIDs is not nil, those of the given invoices.
func (r *PostgresRepository) RevenueScheduleTotals(ctx context.Context, tenantID, companyID string, invoiceIDs []string) (map[string]float64, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT status, COALESCE(SUM(amount), 0)::float8 FROM revenue_schedule_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND ($3::text[] IS NULL OR invoice_id = ANY($3::text[]))
		GROUP BY status`, tenantID, companyID, invoiceIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var status string
		var amount float64
		if err := rows.Scan(&status, &amount); err != nil {
			return nil, err
		}
		out[status] = amount
	}
	return out, rows.Err()
}

// LockRevenueScheduleLine locks one line for its recognition, skipping it
// (nil) when another transaction holds it.
func (r *PostgresRepository) LockRevenueScheduleLine(ctx context.Context, tenantID, companyID, id string) (*financetypes.RevenueScheduleLine, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	lines, err := r.scanRevenueScheduleLines(ctx, `SELECT `+revenueScheduleColumns+` FROM revenue_schedule_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3
		FOR UPDATE SKIP LOCKED`, tenantID, companyID, id)
	if err != nil || len(lines) == 0 {
		return nil, err
	}
	return &lines[0], nil
}

// MarkRevenueScheduleLineRecognized records the journal that recognised a
// pending line.
func (r *PostgresRepository) MarkRevenueScheduleLineRecognized(ctx context.Context, tenantID, companyID, id, journalID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE revenue_schedule_lines
		SET status = 'recognized', journal_id = $4, recognized_at = now(), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND status = 'pending'`,
		tenantID, companyID, id, journalID)
	return err
}

// CloseRevenueScheduleLines takes lines out of the schedule: pending lines
// are cancelled, recognised ones reversed by reversalJournalID.
func (r *PostgresRepository) CloseRevenueScheduleLines(ctx context.Context, tenantID, companyID string, ids []string, reversalJournalID string) error {
	if len(ids) == 0 {
		return nil
	}
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE revenue_schedule_lines
		SET status = CASE WHEN status = 'pending' THEN 'cancelled' ELSE 'reversed' END,
			reversal_journal_id = CASE WHEN status = 'recognized' THEN NULLIF($4, '') END,
			closed_at = now(), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = ANY($3::text[])
		  AND (status = 'pending' OR (status = 'recognized' AND NULLIF($4, '') IS NOT NULL))`,
		tenantID, companyID, ids, reversalJournalID)
	return err
}

func (r *PostgresRepository) scanRevenueScheduleLines(ctx context.Context, sql string, args ...any) ([]financetypes.RevenueScheduleLine, error) {
	rows, err := r.Querier(ctx).Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRevenueScheduleRows(rows)
}

func scanRevenueScheduleRows(rows pgx.Rows) ([]financetypes.RevenueScheduleLine, error) {
	var out []financetypes.RevenueScheduleLine
	for rows.Next() {
		var l financetypes.RevenueScheduleLine
		if err := rows.Scan(&l.ID, &l.TenantID, &l.CompanyID, &l.InvoiceID, &l.SourceType, &l.SourceID, &l.LineNo,
			&l.PeriodStart, &l.PeriodEnd, &l.RecognitionDate, &l.Amount, &l.RevenueAccountID, &l.DeferredAccountID,
			&l.Status, &l.JournalID, &l.RecognizedAt, &l.ReversalJournalID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// RevenueScheduleDue lists, across tenants, the companies with pending lines
// due on or before day: the revenue recognition job's scan, which reads
// every tenant's schedule (the job pool's RLS bypass role).
func RevenueScheduleDue(ctx context.Context, pool db.Pool, day time.Time) ([]financetypes.RevenueScheduleCompany, error) {
	rows, err := pool.Query(tenant.BypassContext(ctx), `
		SELECT DISTINCT l.tenant_id::text, l.company_id
		FROM revenue_schedule_lines l
		JOIN tenants t ON t.id = l.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
		JOIN companies c ON c.id = l.company_id AND c.tenant_id = l.tenant_id
		  AND c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false)
		WHERE l.status = 'pending' AND l.recognition_date <= $1::date
		ORDER BY 1, 2`, day.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []financetypes.RevenueScheduleCompany
	for rows.Next() {
		var c financetypes.RevenueScheduleCompany
		if err := rows.Scan(&c.TenantID, &c.CompanyID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DueRevenueScheduleLineIDs are a company's pending lines due on or before
// day, oldest first, at most limit, after the id after (paging).
func (r *PostgresRepository) DueRevenueScheduleLineIDs(ctx context.Context, tenantID, companyID string, day time.Time, limit int) ([]string, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT id FROM revenue_schedule_lines
		WHERE tenant_id = $1::uuid AND company_id = $2 AND status = 'pending' AND recognition_date <= $3::date
		ORDER BY recognition_date, invoice_id, source_type DESC, line_no
		LIMIT $4`, tenantID, companyID, day.Format(time.DateOnly), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
