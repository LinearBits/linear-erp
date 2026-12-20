package service

import (
	"context"
	"errors"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/pkg/pgerr"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// nextDocumentNumber allocates from a company's document series (sale
// invoices, returns) in the caller's transaction. peekDocumentNumber and
// claimDocumentNumber number a sale without holding the series lock for the
// whole checkout.
var (
	nextDocumentNumber  = docnumber.Next
	peekDocumentNumber  = docnumber.Peek
	claimDocumentNumber = docnumber.Claim
)

// saleNumberAttempts bounds the retries of a checkout whose invoice number
// another till took first.
const saleNumberAttempts = 5

// allocateSaleInvoiceNumber reads the next gap-free per-company invoice
// number without locking the series; claimSaleInvoiceNumber takes it at the
// end of the sale transaction. Client-supplied numbers are never used.
func (s *DefaultService) allocateSaleInvoiceNumber(ctx context.Context, p saleParams) (string, error) {
	n, err := peekDocumentNumber(ctx, s.deps.DB, p.TenantID, p.CompanyID, docnumber.SalesInvoiceSeries)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "sales.invoice_number.allocate_failed", "sales.service", "allocate_invoice_number", err)
	}
	return docnumber.FormatSalesInvoice(n), nil
}

// claimSaleInvoiceNumber takes the sale's invoice number as the transaction's
// last statement, so the series row is locked only until the commit. When
// another till took it first it returns docnumber.ErrNumberTaken and
// withSaleNumberTx runs the checkout again (see saleNumberTaken).
func (s *DefaultService) claimSaleInvoiceNumber(ctx context.Context, p saleParams) error {
	n, err := docnumber.ParseSalesInvoice(p.InvoiceNumber)
	if err != nil {
		return err
	}
	return claimDocumentNumber(ctx, s.deps.DB, p.TenantID, p.CompanyID, docnumber.SalesInvoiceSeries, n)
}

// The unique indexes on a company's sale numbers and invoice numbers.
const (
	saleNumberConstraint    = "ux_sales_company_sale_number"
	invoiceNumberConstraint = "ux_invoices_company_invoice_number"
)

// saleNumberTaken reports that another transaction took the sale's invoice
// number first. Two tills that peek the same number rarely get as far as the
// claim: the second one's sale (or invoice) row hits the number's unique index
// as soon as the first commits.
func saleNumberTaken(err error) bool {
	return errors.Is(err, docnumber.ErrNumberTaken) ||
		pgerr.IsUniqueViolationOf(err, saleNumberConstraint) ||
		pgerr.IsUniqueViolationOf(err, invoiceNumberConstraint)
}

// withSaleNumberTx runs a sale transaction, again (from the start) when its
// invoice number was taken by a concurrent checkout, or when a concurrent
// request with its idempotency key booked or discarded the sale first (see
// markSaleBooked).
func (s *DefaultService) withSaleNumberTx(ctx context.Context, fn db.TxFunc) error {
	for attempt := 1; ; attempt++ {
		err := s.withTx(ctx, fn)
		retry := saleNumberTaken(err) || pgerr.IsUniqueViolationOf(err, idempotencyRecordKeyConstraint)
		if !retry || attempt == saleNumberAttempts {
			return err
		}
		logging.InfraEvent(ctx, slog.LevelInfo, "sales.invoice_number.retry", slog.Int("attempt", attempt), logging.ErrorAttr(err))
	}
}
