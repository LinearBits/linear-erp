package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func listScopedByIDs[T any](
	ctx context.Context,
	repo plugincaps.CRUDPort,
	entity, tenantID, companyID string,
	ids []string,
) (map[string]*T, error) {
	out := make(map[string]*T, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	unique := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	for start := 0; start < len(unique); start += pagination.InternalScanBatch {
		end := min(start+pagination.InternalScanBatch, len(unique))
		filters := map[string]any{"id": map[string]any{"$in": unique[start:end]}}
		if tenantID != "" {
			filters["tenant_id"] = tenantID
		}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		rows, _, err := repo.List(ctx, entity, filters, int32(end-start), 0)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			v, mapErr := conv.ToStructResult[T](row)
			if mapErr != nil {
				return nil, mapErr
			}
			out[conv.AsString(row["id"])] = &v
		}
	}
	return out, nil
}

// promotionRecord is a promotions row as the sales engine reads it.
type promotionRecord struct {
	types.Promotion
	// Usable is status active and not archived.
	Usable bool
}

func promotionRecordFromRow(row map[string]any) (promotionRecord, error) {
	promo, err := conv.ToStructResult[types.Promotion](row)
	if err != nil {
		return promotionRecord{}, err
	}
	return promotionRecord{
		Promotion: promo,
		Usable:    promo.Status == "active" && !promo.Archived && !conv.ToBool(row["voided"]),
	}, nil
}

// loadCompanyPromotions returns companyID's promotions.
func loadCompanyPromotions(
	ctx context.Context,
	promotions plugincaps.PromotionsLookupPort,
	tenantID, companyID string,
) ([]promotionRecord, error) {
	rows, err := listPromotionsPaged(ctx, promotions, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	out := make([]promotionRecord, 0, len(rows))
	for _, row := range rows {
		if !rowVisibleToCompany(row, companyID) {
			continue
		}
		rec, mapErr := promotionRecordFromRow(row)
		if mapErr != nil {
			return nil, fmt.Errorf("map promotion %s: %w", conv.AsString(row["id"]), mapErr)
		}
		out = append(out, rec)
	}
	return out, nil
}

// rowVisibleToCompany reports whether a promotion or coupon row belongs to
// companyID (every such row is company-owned).
func rowVisibleToCompany(row map[string]any, companyID string) bool {
	return strings.TrimSpace(conv.AsString(row["company_id"])) == strings.TrimSpace(companyID)
}

func listPromotionsPaged(
	ctx context.Context,
	promotions plugincaps.PromotionsLookupPort,
	tenantID, companyID string,
) ([]map[string]any, error) {
	if promotions == nil {
		return nil, nil
	}
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(companyID) == "" {
		return nil, apperr.Forbidden("promotion lookup requires tenant and company scope")
	}
	batch := int32(pagination.InternalScanBatch)
	filters := map[string]any{
		"tenant_id":    tenantID,
		"company_id":   companyID,
		"__skip_total": true,
	}
	var all []map[string]any
	var offset int32
	for {
		page, _, err := promotions.ListPromotions(ctx, filters, batch, offset)
		if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
			// The promotions app is off for this company: no promotion applies.
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < int(batch) {
			break
		}
		offset += batch
	}
	return all, nil
}

// lineCategories maps each cart product to its categories (category_id plus
// category_ids), loaded only when a promotion targets categories.
func (e *PromotionEngine) lineCategories(ctx context.Context, in promotionMatchInput, promos []promotionRecord) (map[string][]string, error) {
	out := map[string][]string{}
	needed := false
	for _, p := range promos {
		if p.AppliesTo == "categories" {
			needed = true
			break
		}
	}
	if !needed || e.repo == nil {
		return out, nil
	}
	ids := make([]string, 0, len(in.Items))
	for _, item := range in.Items {
		ids = append(ids, item.ProductID)
	}
	products, err := listScopedByIDs[types.Product](ctx, e.repo, "Product", in.TenantID, in.CompanyID, ids)
	if err != nil {
		return nil, logging.LogInfraErrorAndReturn(ctx, "sales.promotions.load_categories_failed", "sales.promotion_engine", "match", err)
	}
	for id, product := range products {
		cats := append([]string{}, product.CategoryIDs...)
		if product.CategoryID != "" {
			cats = append(cats, product.CategoryID)
		}
		out[id] = cats
	}
	return out, nil
}

// discountableLines are the cart lines a promotion may discount: every line
// but gift cards, whose value is loaded in full.
func (e *PromotionEngine) discountableLines(ctx context.Context, in promotionMatchInput) ([]types.LineItemDTO, []int, error) {
	if e.repo == nil || len(in.Items) == 0 {
		index := make([]int, len(in.Items))
		for i := range index {
			index[i] = i
		}
		return in.Items, index, nil
	}
	ids := make([]string, 0, len(in.Items))
	for _, item := range in.Items {
		ids = append(ids, item.ProductID)
	}
	products, err := listScopedByIDs[types.Product](ctx, e.repo, "Product", in.TenantID, in.CompanyID, ids)
	if err != nil {
		return nil, nil, logging.LogInfraErrorAndReturn(ctx, "sales.promotions.load_products_failed", "sales.promotion_engine", "match", err)
	}
	goods := make([]types.LineItemDTO, 0, len(in.Items))
	index := make([]int, 0, len(in.Items))
	for i, item := range in.Items {
		if product, ok := products[item.ProductID]; ok && isGiftCardProduct(product) {
			continue
		}
		goods = append(goods, item)
		index = append(index, i)
	}
	return goods, index, nil
}

// promotionEligibleLines returns the priced cart lines promo targets:
// applies_to all → every line; products → lines whose product is in
// product_ids; categories → lines whose product is in one of category_ids.
func promotionEligibleLines(
	promo types.Promotion,
	items []types.LineItemDTO,
	categories map[string][]string,
) []types.LineItemDTO {
	var eligible []types.LineItemDTO
	for _, i := range promotionEligibleIndexes(promo, items, categories) {
		eligible = append(eligible, items[i])
	}
	return eligible
}

// promotionEligibleIndexes is promotionEligibleLines as positions in items.
func promotionEligibleIndexes(
	promo types.Promotion,
	items []types.LineItemDTO,
	categories map[string][]string,
) []int {
	var eligible []int
	for i, item := range items {
		if !item.LineTotal.GreaterThan(decimal.Zero) {
			continue
		}
		switch promo.AppliesTo {
		case "products":
			if !slices.Contains(promo.ProductIDs, item.ProductID) {
				continue
			}
		case "categories":
			if !slices.ContainsFunc(categories[item.ProductID], func(c string) bool {
				return slices.Contains(promo.CategoryIDs, c)
			}) {
				continue
			}
		}
		eligible = append(eligible, i)
	}
	return eligible
}
