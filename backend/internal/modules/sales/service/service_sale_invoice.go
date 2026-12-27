package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// invoiceCustomerID returns the sale's customer when it is a customer of the
// company; a walk-in sale has none. An unknown customer id is refused, and so
// is a blocked or archived one, unless an offline till queued the sale before
// it learned of the block.
func invoiceCustomerID(ctx context.Context, customerLookup plugincaps.CustomerLookupPort, customerID string, queued bool) (string, error) {
	customerID = strings.TrimSpace(customerID)
	if customerID == "" {
		return "", nil
	}
	info, err := customerLookup.GetCustomer(ctx, customerID)
	if err != nil {
		return "", err
	}
	if info != nil && !info.IsActive && !queued {
		return "", apperr.Validation("this customer is blocked or archived and cannot buy; ring the sale up without them, or change their status first")
	}
	return customerID, nil
}

// queuedSaleCustomer is the customer of a sale. One an offline till queued may
// name a card that was joined to another since; the sale is the other's.
func (s *DefaultService) queuedSaleCustomer(ctx context.Context, p saleParams) (string, error) {
	if p.QueuedAt == nil || strings.TrimSpace(p.CustomerID) == "" {
		return p.CustomerID, nil
	}
	info, err := s.customerLookup.GetCustomer(ctx, strings.TrimSpace(p.CustomerID))
	if err != nil || info == nil || info.MergedInto == "" {
		return p.CustomerID, err
	}
	return info.MergedInto, nil
}

// stripEmptyOptionalStringKeys removes optional FK/text columns that conv.ToSingleMap
// emits as "" so generic INSERT paths persist SQL NULL instead of invalid FK lookups.
func stripEmptyOptionalStringKeys(m map[string]any, keys ...string) {
	for _, key := range keys {
		if v, ok := m[key].(string); ok && strings.TrimSpace(v) == "" {
			delete(m, key)
		}
	}
}

// saleInvoiceSettlement splits the sale total into the part paid at checkout and
// the part charged to the customer's account. Checkout requires any amount
// above the invoice total, such as a tip, to be paid with another tender.
func saleInvoiceSettlement(p saleParams) (amountPaid, balanceDue float64, status, paymentStatus string) {
	total := p.Total
	due := p.AmountToAcct
	if due.IsNegative() {
		due = decimal.Zero
	}
	if due.GreaterThan(total) {
		due = total
	}
	paid := total.Sub(due)
	switch {
	case !due.IsPositive():
		return paid.InexactFloat64(), 0, "paid", "paid"
	case !paid.IsPositive():
		return 0, due.InexactFloat64(), "sent", "unpaid"
	default:
		return paid.InexactFloat64(), due.InexactFloat64(), "partially_paid", "partially_paid"
	}
}

func (s *DefaultService) createSaleInvoice(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) error {
	amountPaid, balanceDue, status, paymentStatus := saleInvoiceSettlement(p)
	var paidAt *time.Time
	if status == "paid" {
		paidAt = &p.Now
	}
	customerID, err := invoiceCustomerID(ctx, s.customerLookup, p.CustomerID, p.QueuedAt != nil)
	if err != nil {
		return err
	}
	invoice := types.Invoice{
		BaseModel: types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  p.TenantID,
			CompanyID: p.CompanyID,
			CreatedAt: p.Now,
			UpdatedAt: p.Now,
		},
		InvoiceNumber: p.InvoiceNumber,
		InvoiceType:   "sales",
		SaleID:        p.SaleID,
		CustomerID:    customerID,
		CustomerName:  p.CustomerName,
		Status:        status,
		PaymentStatus: paymentStatus,
		PaymentMethod: p.PaymentMethod,
		Currency:      p.Currency,
		InvoiceDate:   &p.Now,
		IssuedAt:      &p.Now,
		PaidAt:        paidAt,
		Subtotal:      p.Subtotal.InexactFloat64(),
		Tax:           p.Tax.InexactFloat64(),
		Discount:      p.Discount.InexactFloat64(),
		Total:         p.Total.InexactFloat64(),
		AmountPaid:    amountPaid,
		BalanceDue:    balanceDue,
		Notes:         p.Notes,
		// DB column is TEXT[] NOT NULL; nil slice becomes SQL NULL via conv.ToSingleMap.
		Attachments: []string{},
	}
	if rawItems, err := json.Marshal(p.Items); err == nil {
		invoice.Items = json.RawMessage(rawItems)
	}
	// The sale's tax per component, under raw_payload "tax_breakdown".
	if breakdown := buildSaleTaxBreakdown(p.Items, money.Decimals(p.Currency)); breakdown != nil {
		invoice.TaxBreakdown = breakdown
	}

	invoiceMap, err := conv.ToSingleMap(invoice)
	if err != nil {
		return err
	}
	if balanceDue > 0 {
		terms, due, err := s.accountSaleTerms(ctx, p, customerID)
		if err != nil {
			return err
		}
		if terms != "" {
			invoiceMap["payment_terms"], invoiceMap["due_at"] = terms, due
		}
	}
	rawPayload := make(map[string]any, len(invoiceMap))
	for key, value := range invoiceMap {
		rawPayload[key] = value
	}
	invoiceMap["raw_payload"] = rawPayload
	// conv.ToSingleMap emits "" for absent optional FK columns; PostgreSQL treats that as a
	// literal FK lookup, not NULL (unlike sales upsert via pgtextOptional).
	stripEmptyOptionalStringKeys(
		invoiceMap,
		"customer_id",
		"supplier_id",
		"supplier_name",
		"goods_receipt_id",
		"voided_by_id",
	)
	// Invoice table has no tags/archived/payment_method columns; mapper emits them from the model.
	for _, key := range []string{"tax_breakdown", "tags", "archived", "payment_method", "archived_at", "archived_by_id", "archive_reason", "version", "deleted_at"} {
		delete(invoiceMap, key)
	}
	stored, err := repo.Create(ctx, "Invoice", invoiceMap)
	if err == nil {
		withoutCardNumbers(ctx, stored)
		err = crud.PublishCreated(ctx, "Invoice", invoice.ID, stored)
	}
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"sales.invoice.create_failed",
			"sales.service",
			"create_invoice",
			err,
		)
	}
	return nil
}
