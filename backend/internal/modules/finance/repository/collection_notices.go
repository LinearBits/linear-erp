package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// CollectionNoticeRepository keeps the reminders emailed to late payers.
type CollectionNoticeRepository interface {
	// LockCollectionCustomer keeps a second reminder to the customer waiting
	// until the caller's transaction ends.
	LockCollectionCustomer(ctx context.Context, tenantID, companyID, customerID string) error
	CollectionNoticeByKey(ctx context.Context, tenantID, companyID, dedupeKey string) (*types.CollectionNotice, error)
	// SaveCollectionNotice writes the notice, or writes over the one already
	// kept under its dedupe key and counts the attempt.
	SaveCollectionNotice(ctx context.Context, notice *types.CollectionNotice) error
	// FinishCollectionNotice says whether the email left, and to whom. With
	// free, a try that failed is not counted.
	FinishCollectionNotice(ctx context.Context, tenantID, companyID, id, status, to string, free bool) error
	// CollectionNotices lists up to perCustomer notices of each customer,
	// newest first; sentOnly leaves out the ones that did not go.
	CollectionNotices(ctx context.Context, tenantID, companyID string, customerIDs []string, perCustomer int, sentOnly bool) ([]types.CollectionNotice, error)
}

const collectionNoticeColumns = `n.id, n.tenant_id::text, n.company_id, n.customer_id, n.stage, n.oldest_invoice_id, n.invoice_ids,
	n.days_overdue, n.amount::float8, n.to_email, n.subject, n.message, n.automatic, n.status, n.dedupe_key, n.attempts,
	n.sent_at, n.created_at, n.updated_at, COALESCE(n.created_by_id, '')`

func scanCollectionNotice(row pgx.CollectableRow) (types.CollectionNotice, error) {
	var n types.CollectionNotice
	err := row.Scan(&n.ID, &n.TenantID, &n.CompanyID, &n.CustomerID, &n.Stage, &n.OldestInvoiceID, &n.InvoiceIDs,
		&n.DaysOverdue, &n.Amount, &n.ToEmail, &n.Subject, &n.Message, &n.Automatic, &n.Status, &n.DedupeKey, &n.Attempts,
		&n.SentAt, &n.CreatedAt, &n.UpdatedAt, &n.CreatedByID)
	return n, err
}

func (r *PostgresRepository) LockCollectionCustomer(ctx context.Context, tenantID, companyID, customerID string) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"collection_notice|"+tenantID+"|"+companyID+"|"+customerID)
	return err
}

func (r *PostgresRepository) CollectionNoticeByKey(ctx context.Context, tenantID, companyID, dedupeKey string) (*types.CollectionNotice, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `SELECT `+collectionNoticeColumns+`
		FROM collection_notices n WHERE n.tenant_id = $1::uuid AND n.company_id = $2 AND n.dedupe_key = $3 FOR UPDATE`,
		tenantID, companyID, dedupeKey)
	if err != nil {
		return nil, err
	}
	notice, err := pgx.CollectExactlyOneRow(rows, scanCollectionNotice)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &notice, err
}

func (r *PostgresRepository) SaveCollectionNotice(ctx context.Context, n *types.CollectionNotice) error {
	if err := r.ResolveScope(ctx, &n.TenantID, &n.CompanyID); err != nil {
		return err
	}
	return r.Querier(ctx).QueryRow(ctx, `
		INSERT INTO collection_notices AS n (id, tenant_id, company_id, customer_id, stage, oldest_invoice_id, invoice_ids,
			days_overdue, amount, to_email, subject, message, automatic, status, dedupe_key, created_by_id)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7::text[], $8, $9::float8::numeric, $10, $11, $12, $13, $14, $15, NULLIF($16, ''))
		ON CONFLICT (tenant_id, company_id, dedupe_key) DO UPDATE SET
			oldest_invoice_id = EXCLUDED.oldest_invoice_id, invoice_ids = EXCLUDED.invoice_ids,
			days_overdue = EXCLUDED.days_overdue, amount = EXCLUDED.amount, to_email = EXCLUDED.to_email,
			subject = EXCLUDED.subject, message = EXCLUDED.message, status = EXCLUDED.status,
			created_by_id = EXCLUDED.created_by_id, attempts = n.attempts + 1, updated_at = now()
		RETURNING n.id, n.attempts, n.created_at, n.updated_at`,
		n.ID, n.TenantID, n.CompanyID, n.CustomerID, n.Stage, n.OldestInvoiceID, n.InvoiceIDs,
		n.DaysOverdue, n.Amount, n.ToEmail, n.Subject, n.Message, n.Automatic, n.Status, n.DedupeKey, n.CreatedByID,
	).Scan(&n.ID, &n.Attempts, &n.CreatedAt, &n.UpdatedAt)
}

func (r *PostgresRepository) FinishCollectionNotice(ctx context.Context, tenantID, companyID, id, status, to string, free bool) error {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		UPDATE collection_notices SET status = $4, sent_at = CASE WHEN $4 = 'sent' THEN now() END, updated_at = now(),
			to_email = $5, attempts = attempts - CASE WHEN $6 THEN 1 ELSE 0 END
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3`, tenantID, companyID, id, status, to, free)
	return err
}

func (r *PostgresRepository) CollectionNotices(ctx context.Context, tenantID, companyID string, customerIDs []string, perCustomer int, sentOnly bool) ([]types.CollectionNotice, error) {
	if err := r.ResolveScope(ctx, &tenantID, &companyID); err != nil {
		return nil, err
	}
	rows, err := r.Querier(ctx).Query(ctx, `SELECT `+collectionNoticeColumns+`
		FROM (
			SELECT c.*, row_number() OVER (PARTITION BY c.customer_id ORDER BY c.created_at DESC, c.id) AS place
			FROM collection_notices c
			WHERE c.tenant_id = $1::uuid AND c.company_id = $2 AND c.customer_id = ANY($3::text[])
				AND (NOT $5::boolean OR c.status = 'sent')
		) n
		WHERE n.place <= $4
		ORDER BY n.created_at DESC, n.id`, tenantID, companyID, customerIDs, perCustomer, sentOnly)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanCollectionNotice)
}

// OverdueCompany is a company customers owe past the due day.
type OverdueCompany struct {
	TenantID  string
	CompanyID string
	Timezone  string
}

// CompaniesWithOverdueInvoices lists the companies with an unpaid sales invoice
// past its due time, across tenants: pool is the job pool.
func CompaniesWithOverdueInvoices(ctx context.Context, pool db.Pool) ([]OverdueCompany, error) {
	rows, err := pool.Query(tenant.BypassContext(ctx), `
		SELECT c.tenant_id::text, c.id, COALESCE(c.timezone, '')
		FROM companies c
		JOIN tenants t ON t.id = c.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
		WHERE c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false) AND EXISTS (
			SELECT 1 FROM invoices i
			WHERE i.tenant_id = c.tenant_id AND i.company_id = c.id AND i.deleted_at IS NULL
				AND COALESCE(i.invoice_type, 'sales') = 'sales' AND COALESCE(i.balance_due, 0) > 0
				AND COALESCE(i.due_at, i.invoice_date, i.created_at) < now()
				AND COALESCE(i.status, '') NOT IN ('draft', 'cancelled', 'canceled', 'voided', 'void'))
		ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (OverdueCompany, error) {
		var c OverdueCompany
		err := row.Scan(&c.TenantID, &c.CompanyID, &c.Timezone)
		return c, err
	})
}
