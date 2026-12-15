package service

import (
	"context"
	"errors"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// saleLineUnitPrice is the unit price the server charges for a sale line: the
// pricing engine's price (the tenant's published pricing logic, else price
// lists, quantity breaks and customer tiers over the catalog price at the
// package tier the quantity reaches). A booking line is charged the booking's
// price, as its invoice would be. A client price is never taken.
func (s *DefaultService) saleLineUnitPrice(ctx context.Context, p saleParams, item types.ProcessSaleItem) (float64, error) {
	if price, ok, err := s.bookingLinePrice(ctx, item); err != nil || ok {
		return price, err
	}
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

func (s *DefaultService) bookingLinePrice(ctx context.Context, item types.ProcessSaleItem) (float64, bool, error) {
	id := strings.TrimSpace(item.AppointmentID)
	if id == "" || s.deps.Registry == nil {
		return 0, false, nil
	}
	port, err := pluginkit.Resolve[plugincaps.SourceBillingPort](ctx, s.deps.Registry, plugincaps.CapBookingBilling)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	pricer, ok := port.(plugincaps.SourceLinePricer)
	if !ok {
		return 0, false, nil
	}
	return pricer.LineUnitPrice(ctx, plugincaps.BillingLine{ProductID: item.ProductID, AppointmentID: id, Quantity: item.Quantity})
}
