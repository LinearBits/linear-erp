package service

import (
	"context"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// offlineTillWindow is how far before a queued sale a change still counts: a
// till without a connection sells at the prices and tax rates it last saw.
const offlineTillWindow = 7 * 24 * time.Hour

type soldAtKey struct{}

// withSoldAt judges what runs for a time (price lists, promotions, coupons,
// contracts, memberships) at the moment an offline till rang the sale up.
func withSoldAt(ctx context.Context, queuedAt *time.Time) context.Context {
	if queuedAt == nil {
		return ctx
	}
	return context.WithValue(ctx, soldAtKey{}, *queuedAt)
}

// sellingTime is the moment a cart is priced at: now, but for a queued sale.
func sellingTime(ctx context.Context) time.Time {
	if at, ok := ctx.Value(soldAtKey{}).(time.Time); ok {
		return at
	}
	return time.Now()
}

// queuedPrices are the catalog prices an offline till may have rung a queued
// sale up at. The customer has paid and left, so a sale priced at one of them
// is booked at what was charged instead of being refused.
type queuedPrices struct {
	svc     *DefaultService
	repo    plugincaps.CRUDPort
	p       saleParams
	loaded  bool
	changes []map[string]any
	kept    []map[string]any
}

// price is the line's unit price: the server's own, or, on a queued sale, the
// till's when the catalog listed exactly that price inside the window.
func (q *queuedPrices) price(ctx context.Context, item types.ProcessSaleItem, product *types.Product, variant *types.ProductVariant, server, modifiers float64, decimals int) (float64, error) {
	if q.p.QueuedAt == nil || q.repo == nil || item.IsGiftCard || item.OpenPrice || strings.TrimSpace(item.AppointmentID) != "" {
		return server, nil
	}
	charged := money.Round(item.UnitPrice.InexactFloat64(), decimals)
	if charged <= 0 || charged == money.Round(server, decimals) {
		return server, nil
	}
	listed := func(price float64) bool {
		return price > 0 && money.Round(price+modifiers, decimals) == charged
	}
	ownPrice := variant != nil && variant.Price > 0
	current := product.Price
	if ownPrice {
		current = variant.Price
	}
	found := listed(current)
	if !found {
		if err := q.load(ctx); err != nil {
			return 0, err
		}
		for _, change := range q.changes {
			variantID := strings.TrimSpace(conv.AsString(change["variant_id"]))
			if conv.AsString(change["product_id"]) != item.ProductID || (variantID != "" && variantID != item.VariantID) || (variantID == "" && ownPrice) {
				continue
			}
			if listed(conv.ToFloat64(change["old_price"])) || listed(conv.ToFloat64(change["new_price"])) {
				found = true
				break
			}
		}
	}
	if !found {
		return server, nil
	}
	q.kept = append(q.kept, map[string]any{
		"product_id": item.ProductID, "variant_id": item.VariantID, "charged": charged, "catalog": server,
	})
	return charged, nil
}

func (q *queuedPrices) load(ctx context.Context) error {
	if q.loaded {
		return nil
	}
	ids := make([]any, 0, len(q.p.Items))
	for _, item := range q.p.Items {
		ids = append(ids, item.ProductID)
	}
	filter := map[string]any{
		"tenant_id": q.p.TenantID, "company_id": q.p.CompanyID,
		"product_id": map[string]any{"$in": ids},
		"effective_at": map[string]any{
			"$gte": q.p.QueuedAt.Add(-offlineTillWindow).UTC().Format(time.RFC3339),
			"$lte": q.p.QueuedAt.UTC().Format(time.RFC3339),
		},
		"__skip_total": true,
	}
	const pageSize int32 = 500
	var all []map[string]any
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := q.repo.List(ctx, "PriceHistory", filter, pageSize, offset)
		if err != nil {
			return err
		}
		all = append(all, rows...)
		if int32(len(rows)) < pageSize {
			break
		}
	}
	q.changes, q.loaded = all, true
	return nil
}

// audit records the lines booked at a price the catalog no longer lists.
func (q *queuedPrices) audit(ctx context.Context) {
	if len(q.kept) == 0 {
		return
	}
	q.svc.WriteAudit(ctx, "offline_sale_price_kept", q.p.SaleID, map[string]any{
		"tenant_id": q.p.TenantID, "company_id": q.p.CompanyID, "register_id": q.p.RegisterID,
		"session_id": q.p.SessionID, "queued_at": q.p.QueuedAt, "lines": q.kept,
	})
}
