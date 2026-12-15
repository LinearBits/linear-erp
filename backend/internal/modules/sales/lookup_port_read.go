package sales

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/shopspring/decimal"

	salesrepo "github.com/LinearBits/linear-erp/internal/modules/sales/repository"
	"github.com/LinearBits/linear-erp/internal/modules/sales/service"
	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func NewSalesLookupPort(repo plugincaps.CRUDPort, pool db.Pool) plugincaps.SalesLookupPort {
	return salesLookupPort{repo: repo, pool: pool}
}

func (p salesLookupPort) GetSaleWithItems(ctx context.Context, tenantID, companyID, saleID string) ([]plugincaps.SaleItemInfo, error) {
	sale, err := p.scopedSale(ctx, tenantID, companyID, saleID)
	if err != nil {
		return nil, err
	}

	rawItems, ok := sale["items"]
	if !ok || rawItems == nil {
		rows, listErr := p.repo.ListData(ctx, "SaleItem", map[string]any{
			"sale_id":    saleID,
			"tenant_id":  tenantID,
			"company_id": companyID,
		}, 500, 0)
		if listErr != nil {
			return nil, listErr
		}
		return saleItemsFromRows(rows), nil
	}

	switch items := rawItems.(type) {
	case []any:
		out := make([]plugincaps.SaleItemInfo, 0, len(items))
		for _, raw := range items {
			row, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			out = append(out, saleItemFromRow(row))
		}
		return out, nil
	case []map[string]any:
		return saleItemsFromRows(items), nil
	default:
		return nil, fmt.Errorf("unsupported sale items payload")
	}
}

func saleItemsFromRows(rows []map[string]any) []plugincaps.SaleItemInfo {
	out := make([]plugincaps.SaleItemInfo, 0, len(rows))
	for _, row := range rows {
		out = append(out, saleItemFromRow(row))
	}
	return out
}

func saleItemFromRow(row map[string]any) plugincaps.SaleItemInfo {
	return plugincaps.SaleItemInfo{
		ProductID: conv.AsString(row["product_id"]),
		Quantity:  conv.ToFloat64(row["quantity"]),
		UnitPrice: decimal.NewFromFloat(conv.ToFloat64(row["unit_price"])),
	}
}

func (p salesLookupPort) GetSale(ctx context.Context, tenantID, companyID, saleID string) (map[string]any, error) {
	return p.scopedSale(ctx, tenantID, companyID, saleID)
}

// scopedSale loads the sale only when it belongs to the given tenant and
// company.
func (p salesLookupPort) scopedSale(ctx context.Context, tenantID, companyID, saleID string) (map[string]any, error) {
	sale, err := p.repo.Get(ctx, "Sale", saleID)
	if err != nil {
		return nil, err
	}
	if sale == nil || conv.AsString(sale["tenant_id"]) != tenantID || conv.AsString(sale["company_id"]) != companyID {
		return nil, apperr.NotFound("Sale", saleID)
	}
	return sale, nil
}

func (p salesLookupPort) ListSales(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.repo.List(ctx, "Sale", filters, limit, offset)
}

func (p salesLookupPort) ListReturns(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.repo.List(ctx, "Return", filters, limit, offset)
}

func (p salesLookupPort) ProductSoldQuantity(ctx context.Context, tenantID, companyID, productID string) (float64, int64, error) {
	if p.pool == nil {
		return 0, 0, apperr.Internal("sales statistics need the database", nil)
	}
	if tenantID == "" || companyID == "" || productID == "" {
		return 0, 0, apperr.Validation("tenant, company and product are required")
	}
	return salesrepo.NewRepository(p.pool).ProductSoldQuantity(ctx, tenantID, companyID, productID)
}

var _ plugincaps.SalesLookupPort = (salesLookupPort{})

func applyPromotionsRequestFromMap(input map[string]any) (types.ApplyPromotionsRequest, error) {
	req := types.ApplyPromotionsRequest{}
	if v, ok := input["customer_id"].(string); ok {
		req.CustomerID = v
	}
	if v, ok := input["channel"].(string); ok {
		req.Channel = v
	}
	if rawCoupons, ok := input["coupons"].([]any); ok {
		for _, raw := range rawCoupons {
			if code := strings.TrimSpace(conv.AsString(raw)); code != "" {
				req.Coupons = append(req.Coupons, code)
			}
		}
	}
	if rawItems, ok := input["items"].([]any); ok {
		for _, raw := range rawItems {
			itemMap, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			item := types.LineItemDTO{}
			if v, ok := itemMap["product_id"].(string); ok {
				item.ProductID = v
			}
			if v, ok := itemMap["variant_id"].(string); ok {
				item.VariantID = v
			}
			item.Quantity = toAdapterFloat(itemMap["quantity"])
			item.UnitPrice = decimal.NewFromFloat(toAdapterFloat(itemMap["unit_price"]))
			req.Items = append(req.Items, item)
		}
	}
	return req, nil
}

func promotionContextFromMatch(m service.PromotionMatchResult) map[string]any {
	applied := make([]map[string]any, 0, len(m.Applied))
	for _, p := range m.Applied {
		applied = append(applied, map[string]any{
			"promotion_id":   p.PromotionID,
			"promotion_name": p.PromotionName,
			"type":           p.Type,
			"discount":       p.Discount,
			"description":    p.Description,
		})
	}
	items := make([]map[string]any, 0, len(m.Items))
	for _, line := range m.Items {
		items = append(items, map[string]any{
			"product_id": line.ProductID,
			"variant_id": line.VariantID,
			"quantity":   line.Quantity,
			"unit_price": line.UnitPrice,
			"line_total": line.LineTotal,
		})
	}
	return map[string]any{
		"items":              items,
		"applied_promotions": applied,
		// Both arrive at the currency's precision (2 or 3 decimals); rounding
		// at 3 only drops float noise. At 2 it cut a fils off a KWD discount.
		"total_discount":    math.Round(m.TotalDiscount*1000) / 1000,
		"cart_total":        math.Round(m.CartTotal*1000) / 1000,
		"item_count":        len(m.Items),
		"channel":           m.Channel,
		"customer_group_id": m.CustomerGroupID,
		"customer_id":       m.CustomerID,
	}
}

func toAdapterFloat(v any) float64 {
	return conv.ToFloat64(v)
}
