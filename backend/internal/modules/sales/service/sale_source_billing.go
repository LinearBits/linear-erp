package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/sourcebilling"
)

func saleBillingSource(p saleParams) plugincaps.BillingSource {
	return plugincaps.BillingSource{
		Type:       plugincaps.BillingSourceSale,
		ID:         p.SaleID,
		CustomerID: strings.TrimSpace(p.CustomerID),
		Currency:   p.Currency,
		Replay:     p.QueuedAt != nil,
	}
}

func saleBillingLines(items []types.ProcessSaleItem) []plugincaps.BillingLine {
	lines := make([]plugincaps.BillingLine, 0, len(items))
	for i, item := range items {
		line := plugincaps.BillingLine{
			Line:          i,
			ProductID:     strings.TrimSpace(item.ProductID),
			AppointmentID: strings.TrimSpace(item.AppointmentID),
			Quantity:      item.Quantity,
		}
		if item.Quantity > 0 {
			line.UnitNet = (item.UnitPrice.InexactFloat64()*item.Quantity - item.DiscountTotal.InexactFloat64()) / item.Quantity
		}
		lines = append(lines, line)
	}
	return lines
}

// billSaleSources issues the event tickets and claims the bookings the
// sale's lines sell, in the sale transaction: a sold-out event or a booking
// already billed refuses the sale (a replayed offline sale issues past
// capacity).
func (s *DefaultService) billSaleSources(ctx context.Context, p saleParams) ([]plugincaps.BilledItem, error) {
	if s.deps.Registry == nil {
		return nil, nil
	}
	items, err := sourcebilling.Bill(ctx, s.deps.Registry, saleBillingSource(p), saleBillingLines(p.Items))
	if err != nil {
		return nil, err
	}
	var tickets []plugincaps.BilledItem
	for _, item := range items {
		if item.Code != "" {
			tickets = append(tickets, item)
		}
	}
	return tickets, nil
}

// replayedSaleTickets lists the tickets a completed sale issued, for a
// replayed request.
func (s *DefaultService) replayedSaleTickets(ctx context.Context, p saleParams, saleID string) []plugincaps.BilledItem {
	p.SaleID = saleID
	tickets, err := s.billSaleSources(ctx, p)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "sales.replayed_sale_tickets_failed", logging.ErrorAttr(err), slog.String("sale_id", saleID))
		return nil
	}
	return tickets
}

// unbillVoidedSale gives back the voided sale's tickets and bookings.
func (s *DefaultService) unbillVoidedSale(ctx context.Context, sale map[string]any, saleID, reason string) error {
	if s.deps.Registry == nil {
		return nil
	}
	return sourcebilling.Reverse(ctx, s.deps.Registry, plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: saleID},
		plugincaps.BillingReversal{Reason: "sale voided: " + reason, Ref: "void:sale:" + saleID})
}

// unbillReturnedItems gives back the tickets and bookings of the returned
// units: from the named sale line, or the sale's lines of that product.
func (s *DefaultService) unbillReturnedItems(ctx context.Context, sale map[string]any, saleID, returnID string, items []ProcessReturnItem) error {
	if s.deps.Registry == nil {
		return nil
	}
	saleItems := conv.ExtractItems(sale["items"])
	src := plugincaps.BillingSource{Type: plugincaps.BillingSourceSale, ID: saleID}
	for _, item := range items {
		if item.Quantity <= 0 {
			continue
		}
		rev := plugincaps.BillingReversal{
			ProductID: strings.TrimSpace(item.ProductID),
			Quantity:  item.Quantity,
			Reason:    "returned",
			Ref:       returnID,
		}
		if item.SaleLineIndex != nil {
			line := *item.SaleLineIndex
			rev.Line = &line
			if line >= 0 && line < len(saleItems) {
				if row, ok := saleItems[line].(map[string]any); ok {
					rev.AppointmentID = strings.TrimSpace(crud.Stringify(row["appointment_id"]))
				}
			}
		} else {
			rev.AppointmentID = returnedAppointment(saleItems, rev.ProductID)
		}
		if err := sourcebilling.Reverse(ctx, s.deps.Registry, src, rev); err != nil {
			return err
		}
	}
	return nil
}

// returnedAppointment is the booking a sale line of the product charged.
func returnedAppointment(saleItems []any, productID string) string {
	for _, raw := range saleItems {
		row, ok := raw.(map[string]any)
		if ok && strings.TrimSpace(crud.Stringify(row["product_id"])) == productID {
			if id := strings.TrimSpace(crud.Stringify(row["appointment_id"])); id != "" {
				return id
			}
		}
	}
	return ""
}
