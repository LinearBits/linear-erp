package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// EInvoiceRepository keeps the electronic invoices. Callers that change one
// hold its invoice's row lock.
type EInvoiceRepository interface {
	// CurrentEInvoice is the invoice's electronic form that was not withdrawn,
	// or nil.
	CurrentEInvoice(ctx context.Context, tenantID, companyID, invoiceID string) (*types.EInvoiceRecord, error)
	InsertEInvoice(ctx context.Context, e *types.EInvoiceRecord) error
	// MoveEInvoice records where it stands now. It fails when it no longer
	// stands where from says.
	MoveEInvoice(ctx context.Context, e *types.EInvoiceRecord, from string) error
}

func (r *PostgresRepository) CurrentEInvoice(ctx context.Context, tenantID, companyID, invoiceID string) (*types.EInvoiceRecord, error) {
	e := &types.EInvoiceRecord{TenantID: tenantID, CompanyID: companyID, InvoiceID: invoiceID}
	err := r.Querier(ctx).QueryRow(ctx, `
		SELECT id, COALESCE(customer_id, ''), document_type, document_number, document_date, provider, state, content, content_hash,
		       provider_reference, provider_messages, COALESCE(made_by_id, ''), created_at
		FROM einvoice_documents
		WHERE tenant_id = $1::uuid AND company_id = $2 AND invoice_id = $3 AND state <> 'withdrawn'`,
		tenantID, companyID, invoiceID).Scan(&e.ID, &e.CustomerID, &e.DocumentType, &e.Number, &e.Date, &e.Provider, &e.State, &e.Content, &e.Hash,
		&e.Reference, &e.Messages, &e.MadeByID, &e.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read electronic invoice: %w", err)
	}
	return e, nil
}

func (r *PostgresRepository) InsertEInvoice(ctx context.Context, e *types.EInvoiceRecord) error {
	err := r.Querier(ctx).QueryRow(ctx, `
		INSERT INTO einvoice_documents (
			id, tenant_id, company_id, invoice_id, customer_id, document_type, document_number, document_date,
			provider, state, content, content_hash, made_by_id
		) VALUES ($1, $2::uuid, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10, $11, $12, NULLIF($13, ''))
		RETURNING created_at`,
		e.ID, e.TenantID, e.CompanyID, e.InvoiceID, e.CustomerID, e.DocumentType, e.Number, e.Date,
		e.Provider, e.State, e.Content, e.Hash, e.MadeByID).Scan(&e.CreatedAt)
	if err != nil {
		return fmt.Errorf("keep electronic invoice: %w", err)
	}
	return nil
}

func (r *PostgresRepository) MoveEInvoice(ctx context.Context, e *types.EInvoiceRecord, from string) error {
	messages := e.Messages
	if messages == nil {
		messages = []string{}
	}
	tag, err := r.Querier(ctx).Exec(ctx, `
		UPDATE einvoice_documents
		SET state = $4, provider_reference = $5, provider_messages = to_jsonb($6::text[]), updated_at = now()
		WHERE tenant_id = $1::uuid AND company_id = $2 AND id = $3 AND state = $7`,
		e.TenantID, e.CompanyID, e.ID, e.State, e.Reference, messages, from)
	if err != nil {
		return fmt.Errorf("move electronic invoice: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.Conflict("the electronic invoice changed meanwhile; look at it again")
	}
	return nil
}
