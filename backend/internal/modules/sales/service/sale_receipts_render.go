package service

import (
	"context"
	"math"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/templateengine"
	"github.com/LinearBits/linear-erp/internal/pkg/validitywindow"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// renderSaleReceipt renders the shared standard receipt with the seller's
// details from the company's settings and the company's default receipt
// template's texts.
func (s *DefaultService) renderSaleReceipt(ctx context.Context, repo plugincaps.CRUDPort, saleRow map[string]any, issued issuedReceipt) (string, error) {
	vars, err := s.saleReceiptContext(ctx, repo, saleRow, issued)
	if err != nil {
		return "", err
	}
	html, err := s.receiptEngine.Render(ctx, templateengine.StandardReceipt, vars, nil)
	if err != nil {
		return "", apperr.Internal("render receipt", err)
	}
	return html, nil
}

func (s *DefaultService) saleReceiptContext(ctx context.Context, repo plugincaps.CRUDPort, saleRow map[string]any, issued issuedReceipt) (map[string]any, error) {
	saleID, companyID := crud.Stringify(saleRow["id"]), crud.Stringify(saleRow["company_id"])
	company, err := repo.Get(ctx, "Company", companyID)
	if err != nil {
		return nil, err
	}
	seller := templateengine.Seller(company)
	currency := strings.ToUpper(strings.TrimSpace(crud.Stringify(saleRow["currency"])))
	if currency == "" {
		currency = strings.ToUpper(crud.Stringify(seller["currency"]))
	}
	labels := templateengine.ReceiptLabels(issued.language)
	title := labels["receipt"]
	if crud.Stringify(seller["tax_id"]) != "" {
		title = labels["tax_invoice"]
	}
	soldAt := conv.ToTime(conv.FirstNonNil(saleRow["sale_date"], saleRow["created_at"]))
	document := map[string]any{
		"title":    title,
		"number":   saleDocumentNumber(saleRow),
		"date":     soldAt.In(validitywindow.Location(crud.Stringify(company["timezone"]))),
		"currency": currency,
		"cashier":  crud.Stringify(saleRow["cashier_name"]),
		"voided":   strings.EqualFold(crud.Stringify(saleRow["status"]), "voided"),
		"copy":     issued.kind == receiptCopy,
		"subtotal": conv.ToFloat64(saleRow["subtotal"]),
		"discount": conv.ToFloat64(saleRow["discount"]),
		"tax":      conv.ToFloat64(saleRow["tax"]),
		"total":    conv.ToFloat64(saleRow["total"]),
		"change":   conv.ToFloat64(saleRow["change_given"]),
		// The tip is part of the sale's payment details, not a sales column.
		"tip": conv.ToFloat64(extractPaymentDetails(saleRow)["tip_amount"]),
	}
	if issued.copyNumber > 0 {
		document["copy_number"] = issued.copyNumber
	}
	if orderType := crud.Stringify(saleRow["order_type"]); orderType != "" {
		document["order_type"] = labels["order_"+orderType]
	}

	templates, _, err := repo.List(ctx, "ReceiptTemplate", map[string]any{
		"company_id": companyID, "is_default": true, "is_active": true, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(templates) > 0 {
		applyReceiptTemplate(document, templates[0])
	}
	if override := extractTaxExemptOverride(saleRow); override != "" {
		if existing := strings.TrimSpace(crud.Stringify(document["footer"])); existing != "" {
			document["footer"] = existing + "\n" + override
		} else {
			document["footer"] = override
		}
	}

	refunded := 0.0
	const returnPageSize int32 = 500
	returnFilters := map[string]any{
		"sale_id": saleID, "company_id": companyID, "tenant_id": crud.Stringify(saleRow["tenant_id"]),
		"__fields": []string{"status", "total"}, "__skip_total": true,
	}
	for offset := int32(0); ; offset += returnPageSize {
		returns, _, err := repo.List(ctx, "Return", returnFilters, returnPageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, r := range returns {
			if strings.EqualFold(crud.Stringify(r["status"]), plugincaps.ReturnStatusCompleted) {
				amount, ok := conv.AsFloat64(r["total"])
				if !ok {
					return nil, apperr.Internal("sale receipt has an invalid completed return total", nil)
				}
				refunded += amount
			}
		}
		if len(returns) < int(returnPageSize) {
			break
		}
	}
	document["refunded"] = refunded

	payments, err := loadSalePaymentTenders(ctx, repo, crud.Stringify(saleRow["tenant_id"]), companyID, saleID)
	if err != nil {
		return nil, err
	}
	// A payment records what it settled; the cash the customer handed over is
	// that plus the change, so the cash line shows the tendered amount and
	// tendered less change adds up to the total.
	change := conv.ToFloat64(saleRow["change_given"])
	changeTender := -1
	for i, payment := range payments {
		if change > 0 && strings.EqualFold(strings.TrimSpace(payment.Method), "cash") {
			changeTender = i
		}
	}
	references := saleTenderReferences(saleRow)
	tenders := make([]any, 0, len(payments))
	for i, payment := range payments {
		amount := payment.Amount
		if i == changeTender {
			amount += change
		}
		label := templateengine.ReceiptTenderLabel(payment.Method, issued.language)
		if reference := references[payment.Method]; reference != "" {
			label += " · " + reference
		}
		tenders = append(tenders, map[string]any{"method": label, "amount": amount})
	}

	items := conv.ExtractItems(saleRow["items"])
	lines := make([]any, 0, len(items))
	pricesIncludeTax := saleRowPricesIncludeTax(saleRow)
	// Tax inside the prices is not a row to add: the receipt prints it under
	// the total it is part of.
	document["tax_included"] = pricesIncludeTax
	snapshotItemName := func(item map[string]any) string {
		for _, key := range []string{"product_name", "item_name", "name"} {
			if value := strings.TrimSpace(crud.Stringify(item[key])); value != "" {
				return value
			}
		}
		return ""
	}
	productNames := make(map[string]string)
	seenMissingProducts := make(map[string]bool)
	var missingProductIDs []any
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok || snapshotItemName(item) != "" {
			continue
		}
		if productID := crud.Stringify(item["product_id"]); productID != "" && !seenMissingProducts[productID] {
			seenMissingProducts[productID] = true
			missingProductIDs = append(missingProductIDs, productID)
		}
	}
	for part := range slices.Chunk(missingProductIDs, pagination.InternalScanBatch) {
		rows, _, err := repo.List(ctx, "Product", map[string]any{
			"id":               map[string]any{"$in": part},
			"include_archived": true,
			"__skip_total":     true,
		}, int32(len(part)), 0)
		if err != nil {
			return nil, err
		}
		for _, product := range rows {
			if crud.Stringify(product["company_id"]) == companyID {
				productNames[crud.Stringify(product["id"])] = strings.TrimSpace(crud.Stringify(product["name"]))
			}
		}
	}

	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		qty, price := conv.ToFloat64(item["quantity"]), conv.ToFloat64(item["unit_price"])
		amount, ok := conv.AsFloat64(conv.FirstNonNil(item["line_total"], item["subtotal"]))
		if !ok {
			amount = qty * price
		}
		// The items snapshot carries the net line before tax (after its share
		// of the discounts, and with tax-inclusive prices less its tax); the
		// receipt lists the gross line at shelf price so the lines add up to the
		// subtotal the discount row is taken from.
		if ok {
			gross := amount + conv.ToFloat64(item["discount_total"])
			if pricesIncludeTax {
				gross += conv.ToFloat64(item["tax_total"])
			}
			if gross != amount {
				amount = gross
				if qty > 0 {
					price = amount / qty
				}
			}
		}
		name := snapshotItemName(item)
		if item["is_service_charge"] == true {
			// Stored as "Service charge 10%"; the wording follows the receipt's language.
			name = conv.AsString(labels["service_charge"]) + strings.TrimPrefix(name, "Service charge")
		}
		if name == "" {
			name = productNames[crud.Stringify(item["product_id"])]
			if name == "" {
				name = conv.AsString(labels["product_unavailable"])
			}
		}
		// The till stores the variant's full name ("T-shirt - M / Black"); it
		// replaces the product name rather than repeating it.
		if variant := strings.TrimSpace(crud.Stringify(item["variant_name"])); variant != "" {
			if strings.HasPrefix(strings.ToLower(variant), strings.ToLower(name)) {
				name = variant
			} else {
				name += " · " + variant
			}
		}
		lines = append(lines, map[string]any{
			"name":     name,
			"quantity": qty, "unit_price": price, "amount": amount,
			"unit": templateengine.ReceiptUnit(crud.Stringify(item["unit_of_measure"]), issued.language),
			"note": receiptLineNote(item, conv.AsString(labels["serial_numbers"])),
		})
	}

	party := map[string]any{"name": crud.Stringify(saleRow["customer_name"])}
	if strings.TrimSpace(crud.Stringify(saleRow["customer_id"])) == "" {
		// No customer on the sale: the till stores its own "Walk-in Customer"
		// wording as the name, which prints in the receipt's language instead.
		party["name"] = labels["walk_in"]
	}
	if customerID := crud.Stringify(saleRow["customer_id"]); customerID != "" {
		customer, err := repo.Get(ctx, "Customer", customerID)
		if err != nil && !apperr.IsNotFound(err) {
			return nil, err
		}
		if customer != nil {
			if strings.TrimSpace(crud.Stringify(party["name"])) == "" {
				party["name"] = strings.TrimSpace(crud.Stringify(conv.FirstNonNil(customer["full_name"], customer["name"], customer["company_name"])))
			}
			party["tax_id"] = crud.Stringify(conv.FirstNonNil(customer["tax_id"], customer["tax_number"]))
		}
	}

	vars := map[string]any{
		"company": receiptSeller(seller, document), "document": document, "party": party, "lines": lines, "tenders": tenders,
	}
	templateengine.ReceiptLocale(vars, document, issued.language, currency)
	return vars, nil
}

// receiptLineNote is what prints under a line: its note, and the serial
// numbers it sold, which a warranty claim is checked against.
func receiptLineNote(item map[string]any, serialLabel string) string {
	var parts []string
	if note := strings.TrimSpace(crud.Stringify(item["notes"])); note != "" {
		parts = append(parts, note)
	}
	var serials []string
	for _, line := range recordedLinePicks([]any{item}) {
		serials = append(serials, line.SerialNumbers...)
	}
	if len(serials) > 0 {
		parts = append(parts, serialLabel+" "+strings.Join(serials, ", "))
	}
	return strings.Join(parts, " · ")
}

// saleRowPricesIncludeTax reports whether a sale was rung up at tax-inclusive
// prices: its total is then subtotal less discount (the tax is inside it),
// not subtotal less discount plus tax.
func saleRowPricesIncludeTax(saleRow map[string]any) bool {
	tax := conv.ToFloat64(saleRow["tax"])
	if tax <= 0 {
		return false
	}
	net := conv.ToFloat64(saleRow["subtotal"]) - conv.ToFloat64(saleRow["discount"])
	total := conv.ToFloat64(saleRow["total"])
	return math.Abs(total-net) < math.Abs(total-(net+tax))
}

func extractTaxExemptOverride(saleRow map[string]any) string {
	var raw map[string]any
	if direct, ok := saleRow["tax_exempt_override"].(map[string]any); ok {
		raw = direct
	} else if rp, ok := saleRow["raw_payload"].(map[string]any); ok {
		if nested, ok := rp["tax_exempt_override"].(map[string]any); ok {
			raw = nested
		}
	}
	if raw == nil {
		return ""
	}
	reason := strings.TrimSpace(crud.Stringify(raw["reason"]))
	cert := strings.TrimSpace(crud.Stringify(raw["certificate"]))
	if reason == "" && cert == "" {
		return ""
	}
	if cert != "" && reason != "" {
		return "Tax exempt: " + reason + " (Cert #" + cert + ")"
	}
	if cert != "" {
		return "Tax exempt (Cert #" + cert + ")"
	}
	return "Tax exempt: " + reason
}
