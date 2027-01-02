package service

import (
	"context"
	"math"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
)

// salesDocumentListPrice is what the till would charge the document's
// customer for quantity of a product (or variant): its price list and
// quantity break over the catalog price, in the back-office "sales" channel.
func (s *DefaultService) salesDocumentListPrice(ctx context.Context, doc map[string]any, productID, variantID string, quantity float64) (float64, error) {
	res, err := s.ResolvePrice(ctx, types.ResolvePriceRequest{
		TenantID: conv.AsString(doc["tenant_id"]), CompanyID: conv.AsString(doc["company_id"]),
		ProductID: productID, VariantID: variantID, CustomerID: strings.TrimSpace(conv.AsString(doc["customer_id"])),
		Quantity: quantity, Channel: "sales",
	})
	if err != nil {
		return 0, err
	}
	return res.FinalPrice.InexactFloat64(), nil
}

// documentPriceProducts shares the minimum-price rows with list pricing.
// Only the discount check also needs the variants' prices.
func (s *DefaultService) documentPriceProducts(
	ctx context.Context,
	lines []salesDocumentLine,
	withVariants bool,
) (map[string]map[string]any, error) {
	if s.catalogLookup == nil {
		return nil, nil
	}
	products, variants := make(map[string]struct{}, len(lines)), map[string]struct{}{}
	for _, line := range lines {
		if line.ProductID == "" {
			continue
		}
		products[line.ProductID] = struct{}{}
		if withVariants && line.VariantID != "" && line.Quantity > 0 {
			variants[line.VariantID] = struct{}{}
		}
	}
	rows, err := documentCatalogRows(ctx, s.catalogLookup, "Product", products)
	if err != nil {
		return nil, err
	}
	if _, err := documentCatalogRows(ctx, s.catalogLookup, "ProductVariant", variants); err != nil {
		return nil, err
	}
	return rows, nil
}

// salesOrderListGross is what the order's lines come to at the till's prices
// (each line at its typed price, or its list price when that is higher), and
// the steepest cut one line takes from its list price, line discount
// included, in percent. A price typed below the list is a discount, so it
// counts against the discount limit like one. rate is what one unit of the
// order's currency is worth in the company's, which the list prices are in.
func (s *DefaultService) salesOrderListGross(ctx context.Context, order map[string]any, lines []salesDocumentLine, rate float64, d int) (gross, maxLinePct float64, err error) {
	for _, l := range lines {
		unit := l.UnitPrice
		if l.ProductID != "" && l.Quantity > 0 {
			list, err := s.salesDocumentListPrice(ctx, order, l.ProductID, l.VariantID, l.Quantity)
			if err != nil {
				return 0, 0, err
			}
			unit = math.Max(unit, list/rate)
		}
		lineList := money.Round(l.Quantity*unit, d)
		gross += lineList
		typed := money.Round(l.Quantity*l.UnitPrice, d)
		discount := l.Discount
		if strings.EqualFold(strings.TrimSpace(l.DiscountType), "percent") {
			discount = typed * l.Discount / 100
		}
		net := typed - math.Max(0, discount)
		if lineList > 0 {
			maxLinePct = math.Max(maxLinePct, (lineList-net)/lineList*100)
		}
	}
	return gross, maxLinePct, nil
}
