package service

import (
	"context"
	"sort"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/pkg/postal"
	"github.com/LinearBits/linear-erp/internal/platform/documents"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// PurchaseOrderPDFRequest names the order to download as a PDF.
type PurchaseOrderPDFRequest struct {
	PurchaseOrderID string `json:"purchase_order_id"`
}

// GetPurchaseOrderPDF draws an order for a caller who may see it and what its
// goods cost.
func (s *DomainService) GetPurchaseOrderPDF(ctx context.Context, req PurchaseOrderPDFRequest) (*documents.File, error) {
	po, err := s.records.Open(ctx, types.EntityPurchaseOrder, req.PurchaseOrderID)
	if err != nil {
		return nil, err
	}
	supplier, err := s.deps.CRUD.Get(ctx, "Vendor", conv.AsString(po["supplier_id"]))
	if err != nil && !apperr.IsNotFound(err) {
		return nil, err
	}
	if err := s.checkReadsOrderPaper(ctx, po, supplier); err != nil {
		return nil, err
	}
	items, err := listPurchaseOrderItems(ctx, s.deps.CRUD, conv.AsString(po["id"]))
	if err != nil {
		return nil, err
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", conv.AsString(po["company_id"]))
	if err != nil {
		return nil, err
	}
	return s.orderPaper(ctx, po, items, company, supplier).File()
}

// checkReadsOrderPaper refuses the order's paper to a caller whose roles hide
// something it prints: of the order, its costs or its supplier.
func (s *DomainService) checkReadsOrderPaper(ctx context.Context, po, supplier map[string]any) error {
	if s.records.ShowsAll(ctx, types.EntityPurchaseOrder, po) && plugincaps.SeesProductCost(ctx, s.authz) &&
		s.records.ShowsFields(ctx, "Vendor", supplier, documents.VendorFields) {
		return nil
	}
	return apperr.Forbidden("Your role does not show everything on this order, so you cannot download it or send it to an address of your own.")
}

// orderPaper is the order's paper with the company's logo.
func (s *DomainService) orderPaper(ctx context.Context, po map[string]any, items []map[string]any, company, supplier map[string]any) *documents.Document {
	paper := purchaseOrderPaper(po, items, company, supplier)
	paper.Logo = s.logos.Of(ctx, conv.AsString(po["tenant_id"]), conv.AsString(company["logo_url"]))
	return paper
}

// purchaseOrderPaper is the order as its supplier reads it: both parties with
// the tax and registration numbers a tax invoice for it must carry, where to
// deliver, and lines and sums that add up to its total.
func purchaseOrderPaper(po map[string]any, items []map[string]any, company, supplier map[string]any) *documents.Document {
	currency := strings.TrimSpace(conv.AsString(po["currency"]))
	// Amounts in the order currency's own minor units (KWD 3, JPY 0).
	decimals := money.Decimals(currency)
	if currency == "" {
		decimals = 2
	}
	amount := func(v float64) string { return documents.Amount(currency, money.Round(v, decimals), decimals) }
	// A unit cost may carry up to four decimals (6.125 a can); it keeps them.
	unitPrice := func(v float64) string {
		places := decimals
		for places < money.MaxDecimals && money.Round(v, places) != money.Round(v, money.MaxDecimals) {
			places++
		}
		return documents.Amount(currency, money.Round(v, places), places)
	}
	loc := companyday.LocationNamed(conv.AsString(company["timezone"]))
	buyer := documents.SellerParty(company)
	d := &documents.Document{
		Title: "Purchase order", Number: strings.TrimSpace(conv.AsString(po["order_number"])),
		Mark: orderMark(conv.AsString(po["status"])), Seller: buyer,
		Parties: []documents.Party{documents.VendorParty("Supplier", supplier)},
		Lines: documents.Table{
			Columns: []documents.Column{{Title: "Item"}, {Title: "Qty", Number: true}, {Title: "Unit cost", Number: true}, {Title: "Amount", Number: true}},
			Empty:   "No lines on this order.",
		},
	}
	for _, fact := range []documents.Fact{
		{Label: "Order date", Value: documents.Day(firstPresent(po["issued_at"], po["created_at"]), loc)},
		{Label: "Deliver by", Value: documents.Day(po["expected_at"], loc)},
		{Label: "Deliver to", Value: postal.Delivery(po, company)},
		{Label: "Payment terms", Value: poTermsLabel(conv.AsString(po["payment_terms"]))},
	} {
		if fact.Value != "" {
			d.Facts = append(d.Facts, fact)
		}
	}
	// Lines in the order they were entered.
	sort.SliceStable(items, func(i, j int) bool {
		return conv.AsString(items[i]["created_at"]) < conv.AsString(items[j]["created_at"])
	})
	for _, it := range items {
		// The amount is less the line's discount, which is said below it. The
		// supplier reads their own code for the item.
		name, sum := documents.Cell{Text: conv.AsString(it["description"])}, documents.Cell{Text: amount(purchaseOrderLineNet(it, decimals))}
		if code := strings.TrimSpace(conv.AsString(it["supplier_sku"])); code != "" {
			name.Detail = "Your code " + code
		}
		if discount := conv.ToFloat64(it["discount_amount"]); discount > 0 {
			sum.Detail = "after " + amount(discount) + " off"
		}
		quantity, unit, price := packs.Printed(it)
		d.Lines.Rows = append(d.Lines.Rows, documents.Row{Cells: []documents.Cell{
			name, {Text: documents.Quantity(quantity, unit)}, {Text: unitPrice(price)}, sum,
		}})
	}
	d.Totals = orderPaperTotals(po, items, amount, decimals)
	if notes := strings.TrimSpace(conv.AsString(po["notes"])); notes != "" {
		d.Sections = []documents.Section{{Title: "Notes", Text: notes}}
	}
	return d
}

func orderPaperTotals(po map[string]any, items []map[string]any, amount func(float64) string, decimals int) []documents.Total {
	subtotal, tax, total := conv.ToFloat64(po["subtotal"]), conv.ToFloat64(po["tax_total"]), conv.ToFloat64(po["total"])
	discount := conv.ToFloat64(po["discount_total"])
	// Exclusive prices add the tax on top of the subtotal. Inclusive ones carry
	// it: the lines less the discount come to the total, and the tax is part of
	// it.
	included := tax > 0 && money.ToMinor(subtotal+tax, decimals) == money.ToMinor(total, decimals) &&
		money.ToMinor(subtotal, decimals) != money.ToMinor(linesLessDiscount(items, decimals, discount), decimals)
	subtotalLabel, taxLabel := "Subtotal", "Tax"
	if included {
		subtotalLabel, taxLabel = "Subtotal before tax", "Tax included"
	}
	var out []documents.Total
	if discount > 0 {
		out = append(out, documents.Total{Label: "Discount", Amount: "-" + amount(discount)})
	}
	return append(out, documents.Total{Label: subtotalLabel, Amount: amount(subtotal)}, documents.Total{Label: taxLabel, Amount: amount(tax)},
		documents.Total{Label: "Total", Amount: amount(total), Strong: true})
}

// orderMark says on the paper that the order is not one to deliver against.
func orderMark(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "draft":
		return "Draft"
	case "pending_approval", "submitted", "pending":
		return "Not approved"
	case "rejected":
		return "Rejected"
	case "cancelled":
		return "Cancelled"
	}
	return ""
}

// poTermsLabel turns a stored term ("net_30") into what a supplier reads ("Net 30").
func poTermsLabel(terms string) string {
	terms = strings.TrimSpace(strings.ReplaceAll(terms, "_", " "))
	if terms == "" {
		return ""
	}
	return strings.ToUpper(terms[:1]) + terms[1:]
}

// firstPresent is the first value that is not nil or blank.
func firstPresent(values ...any) any {
	for _, v := range values {
		if v != nil && strings.TrimSpace(conv.AsString(v)) != "" {
			return v
		}
	}
	return nil
}

func linesLessDiscount(items []map[string]any, decimals int, discount float64) float64 {
	var lines float64
	for _, it := range items {
		lines += purchaseOrderLineNet(it, decimals)
	}
	return lines - discount
}
