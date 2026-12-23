package service

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/orderbilling"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// checkOrderInvoiceBillsOrder runs when a sales invoice linked to a sales order
// is issued. Such an invoice skips the credit, minimum-price and discount
// checks because the order passed them when it was confirmed, so it may only
// bill what the order still has open (orderbilling): each line part of one
// order line, at the order's price and line discount, within the quantity the
// order's other issued invoices left; and its share of the order discount
// (the rest of it on the invoice that leaves nothing open). Each line is
// stamped with the order line it bills and what it bills of goods the order's
// deliveries already sent (stampDeliveredGoods). The caller holds the order's
// lock (rejectOpenSalesOrderInvoice), so two invoices cannot bill the same
// units.
func (s *DefaultService) checkOrderInvoiceBillsOrder(ctx context.Context, doc map[string]any, kind invoicekind.Kind) error {
	if err := clearDeliveredGoods(doc); err != nil {
		return err
	}
	if kind != invoicekind.Sales {
		return nil
	}
	orderID := strings.TrimSpace(conv.AsString(doc["sales_order_id"]))
	if orderID == "" {
		return nil
	}
	order, err := s.Repo().Get(ctx, "SalesOrder", orderID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return apperr.Validation("sales_order_id must identify a sales order in this company")
		}
		return fmt.Errorf("load sales order for invoice: %w", err)
	}
	if order == nil {
		return apperr.Validation("sales_order_id must identify a sales order in this company")
	}
	orderLines, err := orderbilling.ParseLines(order["items"])
	if err != nil {
		return err
	}
	invoiceLines, err := orderbilling.ParseLines(doc["items"])
	if err != nil {
		return err
	}
	billed, billedDiscount, err := s.issuedOrderInvoiceLines(ctx, order, conv.AsString(doc["id"]))
	if err != nil {
		return err
	}
	assigned, open, err := orderbilling.Allocate(orderLines, orderbilling.Remaining(orderLines, billed), invoiceLines)
	if err != nil {
		return err
	}
	pricing, err := docpricing.CompanyPricing(ctx, s.Repo(), conv.AsString(order["company_id"]), conv.AsString(doc["currency"]))
	if err != nil {
		return err
	}
	d := pricing.Decimals
	orderNet, invoiceNet := 0.0, 0.0
	for _, l := range orderLines {
		orderNet += l.Net(d)
	}
	for _, l := range invoiceLines {
		invoiceNet += l.Net(d)
	}
	want := orderbilling.HeaderDiscount(conv.ToFloat64(order["discount_amount"]), orderNet, invoiceNet, billedDiscount, orderbilling.Closes(open), d)
	if got := conv.ToFloat64(doc["discount"]); money.ToMinor(got, d) != money.ToMinor(want, d) {
		return apperr.Validation(fmt.Sprintf("this invoice carries %.*f of the sales order's discount; for what it bills it carries %.*f", d, got, d, want))
	}
	for i, item := range conv.ExtractItems(doc["items"]) {
		if line, ok := item.(map[string]any); ok {
			line[orderbilling.LineField] = assigned[i]
		}
	}
	return s.stampDeliveredGoods(ctx, order, doc, billed)
}

// issuedOrderInvoiceLines are the lines of the order's issued sales invoices
// other than self (drafts, cancelled and voided invoices bill nothing), and
// the order discount they carried.
func (s *DefaultService) issuedOrderInvoiceLines(ctx context.Context, order map[string]any, self string) ([][]orderbilling.Line, float64, error) {
	companyID := strings.TrimSpace(conv.AsString(order["company_id"]))
	self = strings.TrimSpace(self)
	var out [][]orderbilling.Line
	discount := 0.0
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, "Invoice", map[string]any{
			"sales_order_id": conv.AsString(order["id"]), "__skip_total": true,
			"__fields": []string{"id", "company_id", "status", "invoice_type", "items", "discount"},
		}, pageSize, offset)
		if err != nil {
			return nil, 0, fmt.Errorf("list invoices for sales order: %w", err)
		}
		for _, row := range rows {
			if self != "" && strings.TrimSpace(conv.AsString(row["id"])) == self {
				continue
			}
			if other := strings.TrimSpace(conv.AsString(row["company_id"])); companyID != "" && other != "" && other != companyID {
				continue
			}
			if invoicekind.Classify(conv.AsString(row["invoice_type"])) != invoicekind.Sales || !invoiceBillsOrder(conv.AsString(row["status"])) {
				continue
			}
			lines, err := orderbilling.ParseLines(row["items"])
			if err != nil {
				return nil, 0, err
			}
			out = append(out, lines)
			discount += math.Max(0, conv.ToFloat64(row["discount"]))
		}
		if len(rows) < int(pageSize) {
			return out, discount, nil
		}
	}
}

// invoiceBillsOrder: an issued invoice, paid or not.
func invoiceBillsOrder(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "draft", "cancelled", "canceled", "voided", "void":
		return false
	}
	return true
}
