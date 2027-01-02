package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/packs"
	"github.com/LinearBits/linear-erp/internal/platform/docpricing"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// salesDocumentLine is one line of a quotation or sales order. Discount is a
// fixed amount, or a percentage of the line when DiscountType is "percent".
type salesDocumentLine struct {
	ProductID     string  `json:"product_id"`
	VariantID     string  `json:"product_variant_id,omitempty"`
	ProductName   string  `json:"product_name,omitempty"`
	Quantity      float64 `json:"quantity"`
	UnitPrice     float64 `json:"unit_price"`
	Discount      float64 `json:"discount,omitempty"`
	DiscountType  string  `json:"discount_type,omitempty"`
	Subtotal      float64 `json:"subtotal"`
	TaxAmount     float64 `json:"tax_amount"`
	UnitOfMeasure string  `json:"unit_of_measure,omitempty"`
	packs.Fields
}

// priceSalesDocument validates the document's lines and derives the line
// subtotals and taxes and the header totals (docpricing).
func priceSalesDocument(ctx context.Context, doc map[string]any, pricing docpricing.Pricing, taxer docpricing.Taxer) error {
	lines, err := decodeSalesDocumentLines(doc["items"])
	if err != nil {
		return err
	}
	inputs := make([]docpricing.Line, len(lines))
	for i, l := range lines {
		if strings.TrimSpace(l.ProductID) == "" {
			return apperr.Validation("each line needs a product")
		}
		inputs[i] = docpricing.Line{
			ProductID: strings.TrimSpace(l.ProductID), VariantID: l.VariantID,
			Quantity: l.Quantity, UnitPrice: l.UnitPrice, Discount: l.Discount, DiscountType: l.DiscountType,
		}
		inputs[i].PackQuantity, inputs[i].PackPrice = l.Terms()
	}
	discount := 0.0
	if raw := doc["discount_amount"]; raw != nil {
		var valid bool
		discount, valid = conv.AsFloat64(raw)
		if !valid {
			return apperr.Validation("discount_amount must be a finite number")
		}
		doc["discount_amount"] = discount
	}
	priced, err := docpricing.Price(ctx, inputs, discount, pricing, taxer)
	if err != nil {
		return err
	}
	for i := range lines {
		lines[i].ProductID = inputs[i].ProductID
		lines[i].DiscountType = priced.Lines[i].DiscountType
		lines[i].Subtotal = priced.Lines[i].Subtotal
		lines[i].TaxAmount = priced.Lines[i].Tax
	}
	rows, err := conv.ToMaps(lines)
	if err != nil {
		return err
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	doc["items"], doc["subtotal"], doc["tax_amount"], doc["total"] = rows, priced.Subtotal, priced.Tax, priced.Total
	return nil
}

func decodeSalesDocumentLines(raw any) ([]salesDocumentLine, error) {
	var lines []salesDocumentLine
	if raw == nil {
		return lines, nil
	}
	items := conv.ExtractItems(raw)
	if items == nil {
		return nil, apperr.Validation("items must be a list of lines")
	}
	if err := conv.ToStruct(items, &lines); err != nil {
		return nil, apperr.Validation("items must be a list of lines")
	}
	return lines, nil
}

func salesDocumentCustomerName(ctx context.Context, port plugincaps.CRUDPort, customerID, tenantID, companyID string) (string, error) {
	if customerID == "" {
		return "", apperr.Validation("a customer is required")
	}
	customer, err := port.Get(ctx, "Customer", customerID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return "", apperr.Validation("customer not found")
		}
		return "", err
	}
	if customer == nil || conv.AsString(customer["tenant_id"]) != tenantID || conv.AsString(customer["company_id"]) != companyID {
		return "", apperr.Validation("customer does not belong to this company")
	}
	name := strings.TrimSpace(conv.AsString(customer["full_name"]))
	if name == "" {
		return "", apperr.Validation("customer name is missing")
	}
	return name, nil
}

// checkSalesDocumentLines names each line's product as the catalog does when
// the line names none, and refuses a variant of another product and a product
// sold in sizes or colours without the variant: the invoice ships the exact
// variant.
func checkSalesDocumentLines(ctx context.Context, catalog plugincaps.CatalogLookupPort, doc map[string]any) error {
	items := conv.ExtractItems(doc["items"])
	if len(items) > docpricing.MaxLines {
		return apperr.Validation(fmt.Sprintf("a document has at most %d lines", docpricing.MaxLines))
	}
	if len(items) == 0 || catalog == nil {
		return nil
	}
	productIDs, variantIDs, plain := map[string]struct{}{}, map[string]struct{}{}, map[string]struct{}{}
	for _, item := range items {
		line, ok := item.(map[string]any)
		if !ok {
			return apperr.Validation("items must be a list of lines")
		}
		productID := strings.TrimSpace(conv.AsString(line["product_id"]))
		if productID == "" {
			continue
		}
		productIDs[productID] = struct{}{}
		if id := strings.TrimSpace(conv.AsString(line["product_variant_id"])); id != "" {
			variantIDs[id] = struct{}{}
		} else {
			plain[productID] = struct{}{}
		}
	}
	if len(productIDs) == 0 {
		return nil
	}
	products, err := documentCatalogRows(ctx, catalog, "Product", productIDs)
	if err != nil {
		return err
	}
	variants, err := documentCatalogRows(ctx, catalog, "ProductVariant", variantIDs)
	if err != nil {
		return err
	}
	hasVariants, err := productsMatchingVariants(ctx, catalog, plain, map[string]any{"is_active": true})
	if err != nil {
		return err
	}
	if err := nameDocumentProducts(items, products, variants, hasVariants); err != nil {
		return err
	}
	doc["items"] = items
	return nil
}

func nameDocumentProducts(
	items []any,
	products, variants map[string]map[string]any,
	hasVariants map[string]struct{},
) error {
	for _, item := range items {
		line := item.(map[string]any)
		productID := strings.TrimSpace(conv.AsString(line["product_id"]))
		if productID == "" {
			continue
		}
		product, ok := products[productID]
		if !ok {
			return apperr.Validation(fmt.Sprintf("product %s was not found", productID))
		}
		name := strings.TrimSpace(conv.AsString(product["name"]))
		variantID := strings.TrimSpace(conv.AsString(line["product_variant_id"]))
		_, needsVariant := hasVariants[productID]
		switch {
		case variantID != "":
			variant, ok := variants[variantID]
			if !ok || conv.AsString(variant["product_id"]) != productID {
				return apperr.Validation(fmt.Sprintf("the variant on the %s line is not one of its active variants", name))
			}
			if v := strings.TrimSpace(conv.AsString(variant["name"])); v != "" {
				name += " - " + v
			}
		case needsVariant:
			return apperr.Validation(fmt.Sprintf("choose the variant of %s", name))
		}
		if strings.TrimSpace(conv.AsString(line["product_name"])) == "" {
			line["product_name"] = name
		}
	}
	return nil
}

func documentCatalogRows(
	ctx context.Context,
	catalog plugincaps.CatalogLookupPort,
	entity string,
	ids map[string]struct{},
) (map[string]map[string]any, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	filters := map[string]any{"id": map[string]any{"$in": sortedCatalogIDs(ids)}, "__skip_total": true}
	list := catalog.ListProductRecords
	if entity == "ProductVariant" {
		list = catalog.ListVariantRecords
		filters["is_active"] = true
	}
	rows, _, err := list(ctx, filters, int32(len(ids)), 0)
	if err != nil {
		return nil, err
	}
	cachePricingCatalogRows(ctx, entity, rows)
	byID := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		byID[conv.AsString(row["id"])] = row
	}
	return byID, nil
}
