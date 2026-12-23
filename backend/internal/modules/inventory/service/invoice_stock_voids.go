package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Document kinds of invoice_stock_documents.document_kind.
const (
	invoiceStockDocInvoice    = "invoice"
	invoiceStockDocCreditNote = "credit_note"
	invoiceStockDocDelivery   = "delivery"
	// A layaway's sales order: what its bundles were made of when set aside.
	invoiceStockDocSetAside = "set_aside"
)

// claimInvoiceStockDocument serializes the stock operations of one invoice or
// credit note (its issue and its void) until the caller's transaction ends.
// Finance can defer either one on the outbox, which retries a failed delivery
// later, and a void can run directly while its issue still waits there. The
// advisory lock orders them; the upsert of the document's row makes the later
// one fail to serialize when the earlier committed after its snapshot
// (REPEATABLE READ, the platform's isolation level), so it is retried on a
// snapshot that sees what the other moved. Without a SQL transaction (an
// in-memory repository) there is nothing to claim.
func claimInvoiceStockDocument(ctx context.Context, scope tenant.ResolvedScope, kind, documentID string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('invoice_stock:' || $1::text || ':' || $2::text || ':' || $3::text, 0))",
		scope.TenantID, scope.CompanyID, documentID); err != nil {
		return fmt.Errorf("lock invoice stock document: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO invoice_stock_documents (tenant_id, company_id, document_kind, document_id)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id, company_id, document_kind, document_id) DO UPDATE SET updated_at = now()`,
		scope.TenantID, scope.CompanyID, kind, documentID); err != nil {
		return fmt.Errorf("claim invoice stock document: %w", err)
	}
	return nil
}

// invoiceStockVoided reports a void of the document that inventory applied
// before its issue, which the late issue must then skip.
func invoiceStockVoided(ctx context.Context, scope tenant.ResolvedScope, kind, documentID string) (bool, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return false, nil
	}
	var voided bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM invoice_stock_documents
		WHERE tenant_id = $1 AND company_id = $2 AND document_kind = $3 AND document_id = $4 AND state = 'voided')`,
		scope.TenantID, scope.CompanyID, kind, documentID).Scan(&voided); err != nil {
		return false, fmt.Errorf("look up invoice stock void: %w", err)
	}
	return voided, nil
}

// recordInvoiceStockVoid remembers a void that found nothing to reverse, so an
// issue still on its way skips the document instead of shipping goods (or
// restocking returns) for a cancelled one. A draft never issued anything and
// finance can still issue it after cancelling it (cancelled -> sent), so its
// void leaves nothing behind; only an issued document can have an issue in
// flight. doc is the document as it stood before the void.
func recordInvoiceStockVoid(ctx context.Context, scope tenant.ResolvedScope, kind string, doc map[string]any, documentID string) error {
	if strings.EqualFold(strings.TrimSpace(conv.AsString(doc["status"])), "draft") {
		return nil
	}
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO invoice_stock_documents (tenant_id, company_id, document_kind, document_id, state)
		VALUES ($1, $2, $3, $4, 'voided')
		ON CONFLICT (tenant_id, company_id, document_kind, document_id) DO UPDATE SET state = 'voided', updated_at = now()`,
		scope.TenantID, scope.CompanyID, kind, documentID); err != nil {
		return fmt.Errorf("record invoice stock void: %w", err)
	}
	return nil
}
