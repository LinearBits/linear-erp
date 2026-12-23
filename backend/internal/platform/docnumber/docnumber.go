// Package docnumber allocates document numbers (purchase orders, RFQs, ...)
// from each company's gap-free series in document_sequences.
package docnumber

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Next allocates the next value of a company's series. Run it in the
// transaction that writes the document: the row lock serialises concurrent
// allocations, and a rolled-back document gives its number back.
func Next(ctx context.Context, q db.DBTX, tenantID, companyID, series string) (int64, error) {
	q, err := sequenceQuerier(ctx, q, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	var value int64
	err = q.QueryRow(ctx, `
		INSERT INTO document_sequences (tenant_id, company_id, series, next_value)
		VALUES ($1::uuid, $2, $3, 2)
		ON CONFLICT (tenant_id, company_id, series)
		DO UPDATE SET next_value = document_sequences.next_value + 1, updated_at = NOW()
		RETURNING next_value - 1`, tenantID, companyID, series).Scan(&value)
	if err != nil {
		return 0, fmt.Errorf("allocate %s number: %w", series, err)
	}
	return value, nil
}

// NextFrom is Next for a series whose numbers people can also type by hand:
// it never returns less than floor, the first number the caller found free
// among the records, and moves the series past what it returns. Concurrent
// callers serialise on the series row as with Next.
func NextFrom(ctx context.Context, q db.DBTX, tenantID, companyID, series string, floor int64) (int64, error) {
	q, err := sequenceQuerier(ctx, q, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	if floor < 1 {
		floor = 1
	}
	var value int64
	err = q.QueryRow(ctx, `
		INSERT INTO document_sequences (tenant_id, company_id, series, next_value)
		VALUES ($1::uuid, $2, $3, $4::bigint + 1)
		ON CONFLICT (tenant_id, company_id, series)
		DO UPDATE SET next_value = GREATEST(document_sequences.next_value, $4::bigint) + 1, updated_at = NOW()
		RETURNING next_value - 1`, tenantID, companyID, series, floor).Scan(&value)
	if err != nil {
		return 0, fmt.Errorf("allocate %s number: %w", series, err)
	}
	return value, nil
}

// ErrNumberTaken reports that another transaction claimed the number first;
// the caller retries its transaction with a fresh Peek.
var ErrNumberTaken = errors.New("document number was taken by another transaction")

// Peek returns the number the series gives next, without locking the series:
// a document built on it takes the number with Claim at the end of its
// transaction, so the series row is locked only from Claim to commit.
func Peek(ctx context.Context, q db.DBTX, tenantID, companyID, series string) (int64, error) {
	q, err := sequenceQuerier(ctx, q, tenantID, companyID)
	if err != nil {
		return 0, err
	}
	var value int64
	err = q.QueryRow(ctx, `
		SELECT next_value FROM document_sequences
		WHERE tenant_id = $1::uuid AND company_id = $2 AND series = $3`, tenantID, companyID, series).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return 1, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read %s number: %w", series, err)
	}
	return value, nil
}

// Claim takes number n, read with Peek, for the caller's transaction: it
// advances the series past n unless another transaction took n first
// (ErrNumberTaken). Run it as the transaction's last statement; a rolled-back
// document gives its number back, so the series stays gap-free.
func Claim(ctx context.Context, q db.DBTX, tenantID, companyID, series string, n int64) error {
	q, err := sequenceQuerier(ctx, q, tenantID, companyID)
	if err != nil {
		return err
	}
	var value int64
	err = q.QueryRow(ctx, `
		INSERT INTO document_sequences (tenant_id, company_id, series, next_value)
		VALUES ($1::uuid, $2, $3, $4 + 1)
		ON CONFLICT (tenant_id, company_id, series)
		DO UPDATE SET next_value = EXCLUDED.next_value, updated_at = NOW()
		WHERE document_sequences.next_value = $4
		RETURNING next_value`, tenantID, companyID, series, n).Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNumberTaken
	}
	if err != nil {
		return fmt.Errorf("claim %s number: %w", series, err)
	}
	return nil
}

func sequenceQuerier(ctx context.Context, q db.DBTX, tenantID, companyID string) (db.DBTX, error) {
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(companyID) == "" {
		return nil, errors.New("document numbers need a tenant and a company")
	}
	if tx := db.TxFromContext(ctx); tx != nil {
		q = tx
	}
	if q == nil {
		return nil, errors.New("document numbering has no database")
	}
	return q, nil
}

// PaymentSeries is a company's one series of payment numbers (PAY-000042):
// receipts, supplier payments, till tenders, refunds and gift card loads.
const (
	PaymentSeries = "payment"
	PaymentPrefix = "PAY"
)

// FundTransferSeries numbers a company's transfers between its own accounts
// (TRF-000042).
const (
	FundTransferSeries = "fund_transfer"
	FundTransferPrefix = "TRF"
)

// IntercompanyPaymentSeries numbers what a company pays for a sister company,
// or has paid for it (ICP-000042), in each company's own series.
const (
	IntercompanyPaymentSeries = "intercompany_payment"
	IntercompanyPaymentPrefix = "ICP"
)

// WithholdingCertificateSeries numbers the certificates a company gives its
// suppliers for the tax it deducted from their payments (WHT-000042).
const (
	WithholdingCertificateSeries = "withholding_certificate"
	WithholdingCertificatePrefix = "WHT"
)

// CustomerSeries numbers a company's customers (CUS-000042), whether staff,
// the till or the store's signup created them.
const (
	CustomerSeries = "customer"
	CustomerPrefix = "CUS"
)

// AssignIfBlank is Assign for numbers a caller may bring (a customer imported
// with the number the old system gave it): a blank field gets the next one.
func AssignIfBlank(ctx context.Context, q db.DBTX, data map[string]any, field, series, prefix string) error {
	if v, ok := data[field].(string); ok && strings.TrimSpace(v) != "" {
		data[field] = strings.TrimSpace(v)
		return nil
	}
	return Assign(ctx, q, data, field, series, prefix)
}

// SalesInvoiceSeries is a company's one series of sales invoice numbers,
// shared by POS sales and issued invoices.
const SalesInvoiceSeries = "sale_invoice"

// FormatSalesInvoice renders a sales invoice number, e.g. INV-000042, as wide as every other series.
func FormatSalesInvoice(n int64) string {
	return Format("INV", n)
}

// ParseSalesInvoice reads the number of a sales invoice number.
func ParseSalesInvoice(number string) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimPrefix(number, "INV-"), 10, 64)
	if err != nil || !strings.HasPrefix(number, "INV-") {
		return 0, fmt.Errorf("not a sales invoice number: %q", number)
	}
	return n, nil
}

// Format renders a number as PREFIX-000042.
func Format(prefix string, n int64) string {
	return fmt.Sprintf("%s-%06d", prefix, n)
}

// NextFormatted allocates and formats the next number of series.
func NextFormatted(ctx context.Context, q db.DBTX, tenantID, companyID, series, prefix string) (string, error) {
	n, err := Next(ctx, q, tenantID, companyID, series)
	if err != nil {
		return "", err
	}
	return Format(prefix, n), nil
}

// Assign gives a record being created the next number of its company's
// series in field (TKT-000042), replacing any number the caller supplied:
// these numbers are server-assigned. Call it from the create normalizer, which
// runs in the create transaction, so a failed create gives the number back.
func Assign(ctx context.Context, q db.DBTX, data map[string]any, field, series, prefix string) error {
	resolved, err := tenant.ResolveFromPayload(ctx, data)
	if err != nil {
		return err
	}
	number, err := NextFormatted(ctx, q, resolved.TenantID, resolved.CompanyID, series, prefix)
	if err != nil {
		return err
	}
	data[field] = number
	return nil
}
