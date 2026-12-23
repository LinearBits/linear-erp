package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// IntercompanyRepository keeps what two companies of a workspace do with each
// other. A row belongs to both, so callers name the companies they checked
// instead of the one in the request.
type IntercompanyRepository interface {
	// LockIntercompany takes turns between the workspace's writers of these rows.
	LockIntercompany(ctx context.Context, tenantID string) error
	// SisterLinks are how a company knows its sister companies.
	SisterLinks(ctx context.Context, tenantID, companyID string) ([]types.SisterLink, error)
	SetSisterLink(ctx context.Context, tenantID string, link types.SisterLink, userID string) error

	// SisterDocumentOf is the other side of an invoice or bill: its company and
	// id, "" when it has none.
	SisterDocumentOf(ctx context.Context, tenantID, companyID, invoiceID string) (partnerCompanyID, partnerInvoiceID string, err error)
	LinkSisterDocuments(ctx context.Context, tenantID, companyID, invoiceID, partnerCompanyID, partnerInvoiceID, userID string) error
	UnlinkSisterDocument(ctx context.Context, tenantID, companyID, invoiceID string) error
	// UnlinkedBillByReference is a live bill of the supplier that carries the
	// reference and is not linked to an invoice, or "".
	UnlinkedBillByReference(ctx context.Context, tenantID, companyID, supplierID, reference, invoiceType string) (string, error)
	// UnmatchedSisterDocuments are the seller's documents to the buyer whose
	// other side is missing, a draft, cancelled or of another amount, and the
	// buyer's bills no invoice belongs to.
	UnmatchedSisterDocuments(ctx context.Context, tenantID string, seller, buyer types.SisterLink, limit int) ([]types.SisterDocumentRow, error)

	// OpenBillsToPay are the company's bills with something left to pay, oldest
	// due first, without those of one supplier.
	OpenBillsToPay(ctx context.Context, tenantID, companyID, exceptSupplierID string, limit int) ([]types.SisterBillChoice, error)
	InsertIntercompanyPayment(ctx context.Context, p *types.IntercompanyPayment) error
	// LockIntercompanyPayment reads a payment of either company under a row
	// lock, or nil.
	LockIntercompanyPayment(ctx context.Context, tenantID, id string) (*types.IntercompanyPayment, error)
	IntercompanyPayments(ctx context.Context, tenantID, companyID string, limit, offset int) ([]types.IntercompanyPayment, error)
	MarkIntercompanyPaymentVoided(ctx context.Context, p *types.IntercompanyPayment) error
	// IntercompanyPaymentOf is the payment between companies behind a supplier
	// payment, or "".
	IntercompanyPaymentOf(ctx context.Context, tenantID, companyID, paymentID string) (string, error)
	// IntercompanyOwed is what the debtor owes the creditor from posted
	// payments: by currency, in it and in the currency of each one's books.
	IntercompanyOwed(ctx context.Context, tenantID, creditorID, debtorID string) ([]IntercompanyOwed, error)
	// RepaidAfter reports a posted repayment to the creditor in the currency
	// recorded after the payment.
	RepaidAfter(ctx context.Context, p *types.IntercompanyPayment) (bool, error)

	IntercompanyLedger(ctx context.Context, tenantID, companyID, dateFrom, dateTo string) ([]types.IntercompanyLedgerRow, error)
}

// IntercompanyOwed is one currency of what a sister company owes.
type IntercompanyOwed struct {
	Currency                   string
	Amount                     float64
	CreditorAmount, DebtorBase float64
}

func (r *PostgresRepository) LockIntercompany(ctx context.Context, tenantID string) error {
	_, err := r.Querier(ctx).Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('intercompany:' || $1::text, 0))`, tenantID)
	return err
}

func (r *PostgresRepository) SisterLinks(ctx context.Context, tenantID, companyID string) ([]types.SisterLink, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT company_id, partner_company_id, COALESCE(customer_id, ''), COALESCE(supplier_id, '')
		FROM intercompany_partners
		WHERE tenant_id = $1::uuid AND company_id = $2
		ORDER BY partner_company_id`, tenantID, companyID)
	if err != nil {
		return nil, fmt.Errorf("list sister companies: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[types.SisterLink])
}

func (r *PostgresRepository) SetSisterLink(ctx context.Context, tenantID string, link types.SisterLink, userID string) error {
	if link.CustomerID == "" && link.SupplierID == "" {
		_, err := r.Querier(ctx).Exec(ctx, `
			DELETE FROM intercompany_partners WHERE tenant_id = $1::uuid AND company_id = $2 AND partner_company_id = $3`,
			tenantID, link.CompanyID, link.PartnerCompanyID)
		return err
	}
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO intercompany_partners (tenant_id, company_id, partner_company_id, customer_id, supplier_id, created_by_id)
		VALUES ($1::uuid, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, ''))
		ON CONFLICT ON CONSTRAINT intercompany_partners_pair_key DO UPDATE
		SET customer_id = EXCLUDED.customer_id, supplier_id = EXCLUDED.supplier_id, updated_at = now()`,
		tenantID, link.CompanyID, link.PartnerCompanyID, link.CustomerID, link.SupplierID, userID)
	return err
}

func (r *PostgresRepository) SisterDocumentOf(ctx context.Context, tenantID, companyID, invoiceID string) (string, string, error) {
	var company, invoice string
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT CASE WHEN invoice_id = $3 THEN partner_company_id ELSE company_id END,
			CASE WHEN invoice_id = $3 THEN partner_invoice_id ELSE invoice_id END
		FROM intercompany_documents
		WHERE tenant_id = $1::uuid
			AND ((company_id = $2 AND invoice_id = $3) OR (partner_company_id = $2 AND partner_invoice_id = $3))`,
		tenantID, companyID, invoiceID).Scan(&company, &invoice)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	return company, invoice, err
}

func (r *PostgresRepository) LinkSisterDocuments(ctx context.Context, tenantID, companyID, invoiceID, partnerCompanyID, partnerInvoiceID, userID string) error {
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO intercompany_documents (tenant_id, company_id, invoice_id, partner_company_id, partner_invoice_id, created_by_id)
		VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, ''))`,
		tenantID, companyID, invoiceID, partnerCompanyID, partnerInvoiceID, userID)
	return err
}

func (r *PostgresRepository) UnlinkSisterDocument(ctx context.Context, tenantID, companyID, invoiceID string) error {
	_, err := r.Querier(ctx).Exec(ctx, `
		DELETE FROM intercompany_documents WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3`,
		tenantID, companyID, invoiceID)
	return err
}

func (r *PostgresRepository) UnlinkedBillByReference(ctx context.Context, tenantID, companyID, supplierID, reference, invoiceType string) (string, error) {
	var id string
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT b.id FROM invoices b
		WHERE b.tenant_id = $1::uuid AND b.company_id = $2 AND b.supplier_id = $3 AND b.invoice_type = $5
			AND lower(btrim(b.supplier_invoice_ref)) = lower(btrim($4))
			AND b.status NOT IN ('cancelled', 'voided') AND b.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM intercompany_documents d
				WHERE d.tenant_id = b.tenant_id AND d.partner_company_id = b.company_id AND d.partner_invoice_id = b.id)
		ORDER BY b.created_at LIMIT 1`, tenantID, companyID, supplierID, reference, invoiceType).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

const sisterPaperColumns = `COALESCE(%[1]s.id, ''), COALESCE(%[1]s.invoice_number, ''), COALESCE(%[1]s.invoice_type, ''), COALESCE(%[1]s.status, ''),
	COALESCE(to_char(COALESCE(%[1]s.invoice_date, %[1]s.created_at) AT TIME ZONE 'UTC', 'YYYY-MM-DD'), ''), COALESCE(%[1]s.currency, ''), COALESCE(%[1]s.total, 0)::float8`

func (r *PostgresRepository) UnmatchedSisterDocuments(ctx context.Context, tenantID string, seller, buyer types.SisterLink, limit int) ([]types.SisterDocumentRow, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT state, `+fmt.Sprintf(sisterPaperColumns, "i")+`, `+fmt.Sprintf(sisterPaperColumns, "b")+`
		FROM (
			SELECT i.id AS invoice_id, b.id AS bill_id, COALESCE(i.invoice_date, i.created_at) AS day, CASE
					WHEN i.status IN ('cancelled', 'voided') THEN CASE WHEN b.id IS NOT NULL AND b.status NOT IN ('cancelled', 'voided') THEN 'cancelled' END
					WHEN b.id IS NULL THEN 'no_bill'
					WHEN b.status IN ('cancelled', 'voided') THEN 'cancelled'
					WHEN b.total <> i.total OR upper(b.currency) <> upper(i.currency) THEN 'differs'
					WHEN b.status = 'draft' THEN 'draft_bill'
				END AS state
			FROM invoices i
			LEFT JOIN intercompany_documents d ON d.tenant_id = i.tenant_id AND d.company_id = i.company_id AND d.invoice_id = i.id
			LEFT JOIN invoices b ON b.tenant_id = d.tenant_id AND b.company_id = d.partner_company_id AND b.id = d.partner_invoice_id AND b.deleted_at IS NULL
			WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.customer_id = NULLIF($3, '')
				AND i.invoice_type IN ('sales', 'credit_note') AND i.status <> 'draft' AND i.deleted_at IS NULL
			UNION ALL
			SELECT NULL, b.id, COALESCE(b.invoice_date, b.created_at), 'no_invoice'
			FROM invoices b
			WHERE b.tenant_id = $1::uuid AND b.company_id = $4 AND b.supplier_id = NULLIF($5, '')
				AND b.invoice_type IN ('purchase', 'purchase_credit_note') AND b.status NOT IN ('draft', 'cancelled', 'voided') AND b.deleted_at IS NULL
				AND NOT EXISTS (SELECT 1 FROM intercompany_documents d
					WHERE d.tenant_id = b.tenant_id AND d.partner_company_id = b.company_id AND d.partner_invoice_id = b.id)
		) u
		LEFT JOIN invoices i ON i.tenant_id = $1::uuid AND i.id = u.invoice_id
		LEFT JOIN invoices b ON b.tenant_id = $1::uuid AND b.id = u.bill_id
		WHERE state IS NOT NULL
		ORDER BY day DESC, COALESCE(u.invoice_id, u.bill_id)
		LIMIT $6`, tenantID, seller.CompanyID, seller.CustomerID, buyer.CompanyID, buyer.SupplierID, limit)
	if err != nil {
		return nil, fmt.Errorf("compare documents between companies: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (types.SisterDocumentRow, error) {
		var out types.SisterDocumentRow
		var i, b types.SisterPaper
		err := row.Scan(&out.State, &i.ID, &i.Number, &i.Type, &i.Status, &i.Date, &i.Currency, &i.Total,
			&b.ID, &b.Number, &b.Type, &b.Status, &b.Date, &b.Currency, &b.Total)
		if i.ID != "" {
			out.Invoice = &i
		}
		if b.ID != "" {
			out.Bill = &b
		}
		return out, err
	})
}

func (r *PostgresRepository) OpenBillsToPay(ctx context.Context, tenantID, companyID, exceptSupplierID string, limit int) ([]types.SisterBillChoice, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT id, COALESCE(invoice_number, ''), COALESCE(supplier_name, ''), COALESCE(to_char(due_at AT TIME ZONE 'UTC', 'YYYY-MM-DD'), ''),
			upper(COALESCE(currency, '')), balance_due::float8
		FROM invoices
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_type = 'purchase' AND status IN ('sent', 'overdue', 'partially_paid')
			AND balance_due > 0 AND deleted_at IS NULL AND ($3 = '' OR supplier_id IS DISTINCT FROM $3)
		ORDER BY due_at NULLS LAST, created_at, id
		LIMIT $4`, tenantID, companyID, exceptSupplierID, limit)
	if err != nil {
		return nil, fmt.Errorf("list open bills: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[types.SisterBillChoice])
}

func (r *PostgresRepository) InsertIntercompanyPayment(ctx context.Context, p *types.IntercompanyPayment) error {
	_, err := r.Querier(ctx).Exec(ctx, `
		INSERT INTO intercompany_payments (id, tenant_id, company_id, partner_company_id, payment_number, partner_number,
			kind, status, payment_date, amount, currency, account_id, due_account_id, base_amount,
			partner_account_id, partner_due_account_id, partner_base_amount, bill_id, partner_payment_id,
			reference, notes, journal_id, partner_journal_id, created_by_id)
		VALUES ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
			NULLIF($15, ''), $16, $17, NULLIF($18, ''), NULLIF($19, ''), $20, $21, $22, $23, NULLIF($24, ''))`,
		p.ID, p.TenantID, p.CompanyID, p.PartnerCompanyID, p.Number, p.PartnerNumber,
		p.Kind, p.Status, p.Date, postgres.NumericFromFloat64(p.Amount), p.Currency, p.AccountID, p.DueAccountID, postgres.NumericFromFloat64(p.BaseAmount),
		p.PartnerAccountID, p.PartnerDueAccountID, postgres.NumericFromFloat64(p.PartnerBaseAmount), p.BillID, p.PartnerPaymentID,
		p.Reference, p.Notes, p.JournalID, p.PartnerJournalID, p.CreatedByID)
	return err
}

const intercompanyPaymentColumns = `id, tenant_id::text, company_id, partner_company_id, payment_number, partner_number, kind, status, payment_date,
	amount::float8, currency, account_id, due_account_id, base_amount::float8, COALESCE(partner_account_id, ''), partner_due_account_id,
	partner_base_amount::float8, COALESCE(bill_id, ''), COALESCE(partner_payment_id, ''), reference, notes, journal_id, partner_journal_id,
	COALESCE(void_journal_id, ''), COALESCE(partner_void_journal_id, ''), void_reason, voided_at, COALESCE(voided_by_id, ''),
	COALESCE(created_by_id, ''), created_at`

func scanIntercompanyPayment(row pgx.CollectableRow) (types.IntercompanyPayment, error) {
	var p types.IntercompanyPayment
	err := row.Scan(&p.ID, &p.TenantID, &p.CompanyID, &p.PartnerCompanyID, &p.Number, &p.PartnerNumber, &p.Kind, &p.Status, &p.Date,
		&p.Amount, &p.Currency, &p.AccountID, &p.DueAccountID, &p.BaseAmount, &p.PartnerAccountID, &p.PartnerDueAccountID,
		&p.PartnerBaseAmount, &p.BillID, &p.PartnerPaymentID, &p.Reference, &p.Notes, &p.JournalID, &p.PartnerJournalID,
		&p.VoidJournalID, &p.PartnerVoidJournalID, &p.VoidReason, &p.VoidedAt, &p.VoidedByID, &p.CreatedByID, &p.CreatedAt)
	return p, err
}

func (r *PostgresRepository) LockIntercompanyPayment(ctx context.Context, tenantID, id string) (*types.IntercompanyPayment, error) {
	rows, err := r.Querier(ctx).Query(ctx, `SELECT `+intercompanyPaymentColumns+`
		FROM intercompany_payments WHERE tenant_id = $1::uuid AND id = $2 FOR UPDATE`, tenantID, id)
	if err != nil {
		return nil, err
	}
	p, err := pgx.CollectExactlyOneRow(rows, scanIntercompanyPayment)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PostgresRepository) IntercompanyPayments(ctx context.Context, tenantID, companyID string, limit, offset int) ([]types.IntercompanyPayment, error) {
	rows, err := r.Querier(ctx).Query(ctx, `SELECT `+intercompanyPaymentColumns+`
		FROM intercompany_payments
		WHERE tenant_id = $1::uuid AND (company_id = $2 OR partner_company_id = $2)
		ORDER BY payment_date DESC, created_at DESC, id
		LIMIT $3 OFFSET $4`, tenantID, companyID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("list payments between companies: %w", err)
	}
	return pgx.CollectRows(rows, scanIntercompanyPayment)
}

func (r *PostgresRepository) MarkIntercompanyPaymentVoided(ctx context.Context, p *types.IntercompanyPayment) error {
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE intercompany_payments
		SET status = 'voided', void_journal_id = $3, partner_void_journal_id = $4, void_reason = $5, voided_at = $6,
			voided_by_id = NULLIF($7, ''), updated_at = now()
		WHERE tenant_id = $1::uuid AND id = $2 AND status = 'posted'`,
		p.TenantID, p.ID, p.VoidJournalID, p.PartnerVoidJournalID, p.VoidReason, p.VoidedAt, p.VoidedByID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return apperr.Conflict("the payment is already taken back")
	}
	return nil
}

func (r *PostgresRepository) IntercompanyPaymentOf(ctx context.Context, tenantID, companyID, paymentID string) (string, error) {
	var id string
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT id FROM intercompany_payments
		WHERE tenant_id = $1::uuid AND partner_company_id = $2 AND partner_payment_id = $3`, tenantID, companyID, paymentID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (r *PostgresRepository) IntercompanyOwed(ctx context.Context, tenantID, creditorID, debtorID string) ([]IntercompanyOwed, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT currency, SUM(amount)::float8, SUM(creditor)::float8, SUM(debtor)::float8
		FROM (
			SELECT currency, amount, base_amount AS creditor, partner_base_amount AS debtor
			FROM intercompany_payments
			WHERE tenant_id = $1::uuid AND company_id = $2 AND partner_company_id = $3 AND kind <> 'repayment' AND status = 'posted'
			UNION ALL
			SELECT currency, -amount, -partner_base_amount, -base_amount
			FROM intercompany_payments
			WHERE tenant_id = $1::uuid AND company_id = $3 AND partner_company_id = $2 AND kind = 'repayment' AND status = 'posted'
		) moved
		GROUP BY currency
		HAVING SUM(amount) <> 0
		ORDER BY currency`, tenantID, creditorID, debtorID)
	if err != nil {
		return nil, fmt.Errorf("read what sister companies owe: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IntercompanyOwed])
}

func (r *PostgresRepository) RepaidAfter(ctx context.Context, p *types.IntercompanyPayment) (bool, error) {
	var repaid bool
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM intercompany_payments
			WHERE tenant_id = $1::uuid AND company_id = $2 AND partner_company_id = $3 AND currency = $4
				AND kind = 'repayment' AND status = 'posted' AND created_at >= $5)`,
		p.TenantID, p.PartnerCompanyID, p.CompanyID, p.Currency, p.CreatedAt).Scan(&repaid)
	return repaid, err
}
