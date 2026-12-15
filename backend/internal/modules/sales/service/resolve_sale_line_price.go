package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
)

// saleLineUnitPrice is the unit price the server charges for a sale line: the
// pricing engine's price (the tenant's published pricing logic, else price
// lists, quantity breaks and customer tiers over the catalog price at the
// package tier the quantity reaches). A client price is never taken.
func (s *DefaultService) saleLineUnitPrice(ctx context.Context, p saleParams, item types.ProcessSaleItem) (float64, error) {
	resolved, err := s.resolvePriceWithLogic(ctx, types.ResolvePriceRequest{
		TenantID:          p.TenantID,
		CompanyID:         p.CompanyID,
		ProductID:         item.ProductID,
		VariantID:         item.VariantID,
		CustomerID:        p.CustomerID,
		ActivePriceListID: item.PriceListID,
		Quantity:          item.Quantity,
		Channel:           "pos",
	})
	if err != nil {
		return 0, err
	}
	return resolved.FinalPrice.InexactFloat64(), nil
}
