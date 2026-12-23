package service

import (
	"context"
	"errors"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// finishOnlineOrder ties the online order the sale takes the money for to it,
// in the sale transaction: an order another sale paid, or one that was called
// off, refuses the sale.
func (s *DefaultService) finishOnlineOrder(ctx context.Context, p saleParams) error {
	if p.OnlineOrderID == "" {
		return nil
	}
	port, err := pluginkit.Resolve[plugincaps.OnlineOrderSalesPort](ctx, s.deps.Registry, plugincaps.CapOnlineOrders)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return apperr.Validation("Online orders are not available right now.")
	}
	if err != nil {
		return err
	}
	return port.OrderSold(ctx, plugincaps.OnlineOrderSale{
		OrderID: p.OnlineOrderID, SaleID: p.SaleID, CustomerID: p.CustomerID, RegisterID: p.RegisterID, Replay: p.QueuedAt != nil,
	})
}

// reopenOnlineOrder makes the online order a voided sale paid for wait for
// payment again.
func (s *DefaultService) reopenOnlineOrder(ctx context.Context, saleID string) error {
	if s.deps.Registry == nil {
		return nil
	}
	port, err := pluginkit.ResolveToUndo[plugincaps.OnlineOrderSalesPort](ctx, s.deps.Registry, plugincaps.CapOnlineOrders)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	return port.SaleVoided(ctx, saleID)
}
