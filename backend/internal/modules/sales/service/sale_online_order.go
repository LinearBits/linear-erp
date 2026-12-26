package service

import (
	"context"
	"errors"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// prepaidOrderTender is what a guest paid on the ordering page, taken by the
// sale that rings the order up. The order holds the money; OrderSold checks the
// amount against it.
const prepaidOrderTender = plugincaps.PrepaidOrderTender

// finishOnlineOrder ties the online order the sale takes the money for to it,
// in the sale transaction: an order another sale paid, or one that was called
// off, refuses the sale.
func (s *DefaultService) finishOnlineOrder(ctx context.Context, p saleParams) error {
	prepaid := 0.0
	for _, t := range p.Tenders {
		if t.Method == prepaidOrderTender {
			prepaid += t.Amount.InexactFloat64()
		}
	}
	if p.OnlineOrderID == "" {
		if prepaid > 0 {
			// Without its order the tender is backed by nothing.
			return apperr.Validation("a prepaid_order payment needs the online order it pays (online_order_id)")
		}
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
		Total: saleRound(p, p.Total.InexactFloat64()), Prepaid: saleRound(p, prepaid),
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

func (s *DefaultService) onlineOrderReturnRefundPort(ctx context.Context) (plugincaps.OnlineOrderReturnRefundPort, error) {
	if s.deps.Registry == nil {
		return nil, nil //nolint:nilnil // Online orders are optional.
	}
	port, err := pluginkit.ResolveToUndo[plugincaps.OnlineOrderSalesPort](ctx, s.deps.Registry, plugincaps.CapOnlineOrders)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, nil //nolint:nilnil // Online orders are optional.
	}
	if err != nil {
		return nil, err
	}
	rr, ok := port.(plugincaps.OnlineOrderReturnRefundPort)
	if !ok {
		return nil, nil //nolint:nilnil // Provider does not queue return refunds.
	}
	return rr, nil
}

func (s *DefaultService) canRefundPrepaidOnlineOrder(ctx context.Context, saleID string) (bool, error) {
	port, err := s.onlineOrderReturnRefundPort(ctx)
	if err != nil || port == nil {
		return false, err
	}
	return port.HasPaidOnlineOrder(ctx, saleID)
}

func (s *DefaultService) queueOnlineOrderReturnRefund(ctx context.Context, saleID, returnID string, amount float64, currency string) (bool, error) {
	port, err := s.onlineOrderReturnRefundPort(ctx)
	if err != nil || port == nil {
		return false, err
	}
	return port.QueueReturnRefund(ctx, plugincaps.OnlineOrderReturnRefund{
		SaleID: saleID, ReturnID: returnID, Amount: amount, Currency: currency,
	})
}
