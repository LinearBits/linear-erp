package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// KeepSetAsideBundles records what the order's bundles are made of now, for the
// goods set aside for its customer (plugincaps.SalesOrderStockPort).
func (s *DefaultService) KeepSetAsideBundles(ctx context.Context, order map[string]any) error {
	orderID := strings.TrimSpace(conv.AsString(order["id"]))
	scope, err := tenant.ResolveScope(ctx, conv.AsString(order["tenant_id"]), conv.AsString(order["company_id"]))
	if err != nil {
		return err
	}
	items, err := decodeInvoiceItems(order["items"])
	if err != nil {
		return err
	}
	lines, err := stockLinesFromItems(items, "")
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		_, bundles, err := s.expandBundles(txCtx, scope, lines, nil, false)
		if err != nil || len(bundles) == 0 {
			return err
		}
		if err := claimInvoiceStockDocument(txCtx, scope, invoiceStockDocSetAside, orderID); err != nil {
			return err
		}
		return recordShippedBundles(txCtx, scope, invoiceStockDocSetAside, orderID, bundles)
	})
}

// setAsideBundles is what the order's bundles were made of when its goods were
// set aside for the customer. It is none for any other order: its goods are
// picked when they are sent, as the bundles are then.
func (s *DefaultService) setAsideBundles(ctx context.Context, scope tenant.ResolvedScope, orderID string) (shippedBundles, error) {
	q := s.querier(ctx)
	if q == nil {
		return nil, nil
	}
	return recordedBundles(ctx, q, scope, invoiceStockDocSetAside, strings.TrimSpace(orderID))
}
