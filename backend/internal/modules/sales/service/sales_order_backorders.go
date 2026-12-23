package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/salessettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A company may let a sales order be confirmed with part of its stock missing
// (Settings, Sales & CRM). The order then holds what there is and is marked as
// waiting (has_backorder) until the rest is set aside for it.

// TopUpBackorders sets aside stock that became free for the orders waiting
// for it, the oldest first: those with a line of productID or of a bundle it is
// a part of, or all of them when it is empty. Each order is its own transaction, so one that cannot be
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
	type waitingOrder struct {
		id, date string
		products []string
	}
	var found []waitingOrder
	var products []string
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
			order := waitingOrder{
				id:   conv.AsString(row["id"]),
				date: conv.AsString(row["order_date"]) + conv.AsString(row["created_at"]),
			}
			for _, item := range conv.ExtractItems(row["items"]) {
				if line, ok := item.(map[string]any); ok {
					if id := conv.AsString(line["product_id"]); id != "" {
						order.products = append(order.products, id)
					}
				}
			}
			found, products = append(found, order), append(products, order.products...)
		}
		if len(rows) < int(pageSize) {
			break
		}
	}
	if productID != "" && len(found) > 0 {
		takes, err := s.productsTaking(ctx, companyID, productID, products)
		if err != nil {
			return nil, err
		}
		found = slices.DeleteFunc(found, func(o waitingOrder) bool {
			return !slices.ContainsFunc(o.products, func(id string) bool { return takes[id] })
		})
	}
	slices.SortStableFunc(found, func(a, b waitingOrder) int { return strings.Compare(a.date, b.date) })
	ids := make([]string, len(found))
	for i := range found {
		ids[i] = found[i].id
	}
	return ids, nil
}

// productsTaking are those of products whose sale takes productID out of stock:
// itself, and the bundles it is a part of.
func (s *DefaultService) productsTaking(ctx context.Context, companyID, productID string, products []string) (map[string]bool, error) {
	takes := map[string]bool{productID: true}
	catalog, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CatalogStockFactsCapability)
	if err != nil || !ok {
		return takes, err
	}
	slices.Sort(products)
	lists, err := catalog.ProductParts(ctx, tenant.FromContext(ctx).TenantID, companyID, slices.Compact(products))
	if err != nil {
		return nil, err
	}
	for made, list := range lists {
		if list.Bundle && slices.ContainsFunc(list.Parts, func(p plugincaps.ProductPart) bool { return p.ProductID == productID }) {
			takes[made.ProductID] = true
		}
	}
	return takes, nil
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
