package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Gift card value sold on a sale is a liability, not revenue: it earns no
// commission, and returning it takes none back. A line is a gift card when its
// product's product_type is gift_card (POS open-value cards are recorded
// against the company's SYS-GIFT-CARD product of that type) or when the line
// itself is flagged is_gift_card.
const giftCardProductType = "gift_card"

// lineFlaggedGiftCard reads is_gift_card from the line or its raw payload.
func lineFlaggedGiftCard(row map[string]any) bool {
	if conv.ToBool(row["is_gift_card"]) {
		return true
	}
	payload, _ := conv.JSONObject(row["raw_payload"])
	return conv.ToBool(payload["is_gift_card"])
}

// giftCardProducts classifies products once per event; decimals are the
// company currency's, which gift card sums are rounded to.
type giftCardProducts struct {
	crud     plugincaps.CRUDPort
	scope    tenant.Scope
	decimals int
	seen     map[string]bool
}

func newGiftCardProducts(crud plugincaps.CRUDPort, scope tenant.Scope, decimals int) *giftCardProducts {
	return &giftCardProducts{crud: crud, scope: scope, decimals: decimals, seen: map[string]bool{}}
}

// preload classifies every product on the page in one list, so a sale with
// many lines does not Get each product.
func (g *giftCardProducts) preload(ctx context.Context, rows []map[string]any) error {
	ids := make([]string, 0)
	pending := map[string]struct{}{}
	for _, row := range rows {
		if lineFlaggedGiftCard(row) {
			continue
		}
		id := strings.TrimSpace(conv.AsString(row["product_id"]))
		if id == "" {
			continue
		}
		if _, ok := g.seen[id]; ok {
			continue
		}
		if _, ok := pending[id]; ok {
			continue
		}
		pending[id] = struct{}{}
		ids = append(ids, id)
	}
	const chunk = 200
	for start := 0; start < len(ids); start += chunk {
		end := start + chunk
		if end > len(ids) {
			end = len(ids)
		}
		part := ids[start:end]
		products, _, err := g.crud.List(ctx, "Product", map[string]any{
			"tenant_id":  g.scope.TenantID,
			"company_id": g.scope.CompanyID,
			"id":         map[string]any{"$in": part},
		}, int32(len(part)), 0)
		if err != nil {
			return err
		}
		for _, product := range products {
			id := strings.TrimSpace(conv.AsString(product["id"]))
			if id == "" || !rowInScope(product, g.scope) {
				continue
			}
			g.seen[id] = conv.AsString(product["product_type"]) == giftCardProductType
		}
	}
	return nil
}

func (g *giftCardProducts) isGiftCardLine(ctx context.Context, row map[string]any) (bool, error) {
	if lineFlaggedGiftCard(row) {
		return true, nil
	}
	productID := strings.TrimSpace(conv.AsString(row["product_id"]))
	if productID == "" {
		return false, nil
	}
	if v, ok := g.seen[productID]; ok {
		return v, nil
	}
	if err := g.preload(ctx, []map[string]any{row}); err != nil {
		return false, err
	}
	if v, ok := g.seen[productID]; ok {
		return v, nil
	}
	product, err := g.crud.Get(ctx, "Product", productID)
	if err != nil {
		if apperr.IsNotFound(err) {
			g.seen[productID] = false
			return false, nil
		}
		return false, err
	}
	gift := rowInScope(product, g.scope) && conv.AsString(product["product_type"]) == giftCardProductType
	g.seen[productID] = gift
	return gift, nil
}

// saleGiftCardNet sums the net of a sale's gift card lines.
func saleGiftCardNet(ctx context.Context, crud plugincaps.CRUDPort, gc *giftCardProducts, saleID string) (float64, error) {
	const pageSize int32 = 500
	var total float64
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := crud.List(ctx, "SaleItem", map[string]any{
			"tenant_id":  gc.scope.TenantID,
			"company_id": gc.scope.CompanyID,
			"sale_id":    saleID,
		}, pageSize, offset)
		if err != nil {
			return 0, err
		}
		if err := gc.preload(ctx, rows); err != nil {
			return 0, err
		}
		for _, row := range rows {
			gift, err := gc.isGiftCardLine(ctx, row)
			if err != nil {
				return 0, err
			}
			if gift {
				if net := conv.ToFloat64(row["line_total"]); net > 0 {
					total += net
				}
			}
		}
		if int32(len(rows)) < pageSize {
			break
		}
	}
	return money.Round(total, gc.decimals), nil
}

// returnGiftCardNet sums the pre-tax refund value of a return's gift card
// lines (the same measure returnNetAmount uses for the whole return).
func returnGiftCardNet(ctx context.Context, gc *giftCardProducts, ret map[string]any) (float64, error) {
	items := conv.ExtractItems(ret["items"])
	rows := make([]map[string]any, 0, len(items))
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if ok {
			rows = append(rows, item)
		}
	}
	if err := gc.preload(ctx, rows); err != nil {
		return 0, err
	}
	var total float64
	for _, raw := range items {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		gift, err := gc.isGiftCardLine(ctx, item)
		if err != nil {
			return 0, err
		}
		if !gift {
			continue
		}
		if net := conv.ToFloat64(item["subtotal"]); net > 0 {
			total += net
		}
	}
	return money.Round(total, gc.decimals), nil
}

func netOfGiftCards(amount, giftCards float64, decimals int) float64 {
	net := money.Round(amount-giftCards, decimals)
	if net < 0 {
		return 0
	}
	return net
}
