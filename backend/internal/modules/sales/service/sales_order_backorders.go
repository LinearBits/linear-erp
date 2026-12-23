package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
)

// A company may let a sales order be confirmed with part of its stock missing
// (Settings, Sales & CRM). The order then holds what there is and is marked as
// waiting (has_backorder) until the rest is set aside for it.

// TopUpBackorders sets aside stock that became free for the orders waiting
// for it, the oldest first: those with a line of productID, or all of them
// when it is empty. Each order is its own transaction, so one that cannot be
// topped up does not hold back the rest.
func (s *DefaultService) TopUpBackorders(ctx context.Context, companyID, productID string) error {
	settings, err := salessettings.Load(ctx, s.Repo(), companyID)
	if err != nil || !settings.AllowBackorders {
		return err
	}
	port, err := s.salesOrderStock(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	waiting, err := s.waitingOrders(ctx, companyID, productID)
	if err != nil {
		return err
	}
	var failed error
	for _, id := range waiting {
		if err := s.topUpBackorder(ctx, port, id); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	return failed
}

func (s *DefaultService) waitingOrders(ctx context.Context, companyID, productID string) ([]string, error) {
	type waitingOrder struct{ id, date string }
	var found []waitingOrder
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := s.Repo().List(ctx, entitySalesOrder, map[string]any{
			"company_id": companyID, "has_backorder": true, "__skip_total": true,
			"status":   map[string]any{"$in": []string{salesOrderConfirmed, salesOrderProcessing}},
			"__fields": []string{"id", "order_date", "created_at", "items"},
		}, pageSize, offset)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if productID != "" && !slices.ContainsFunc(conv.ExtractItems(row["items"]), func(item any) bool {
				line, ok := item.(map[string]any)
				return ok && conv.AsString(line["product_id"]) == productID
			}) {
				continue
			}
			found = append(found, waitingOrder{
				id:   conv.AsString(row["id"]),
				date: conv.AsString(row["order_date"]) + conv.AsString(row["created_at"]),
			})
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	slices.SortStableFunc(found, func(a, b waitingOrder) int { return strings.Compare(a.date, b.date) })
	ids := make([]string, len(found))
	for i := range found {
		ids[i] = found[i].id
	}
	return ids, nil
}

func (s *DefaultService) topUpBackorder(ctx context.Context, port plugincaps.SalesOrderStockPort, id string) error {
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		order, err := s.lockOrder(txCtx, id)
		if err != nil {
			return err
		}
		if status := conv.AsString(order["status"]); !conv.ToBool(order["has_backorder"]) ||
			(status != salesOrderConfirmed && status != salesOrderProcessing) {
			return nil
		}
		warehouseID, err := s.orderWarehouse(txCtx, order)
		if err != nil {
			return err
		}
		if err := port.HoldAvailableSalesOrderStock(txCtx, order, warehouseID); err != nil {
			return err
		}
		return s.refreshBackorder(txCtx, port, order)
	})
}
