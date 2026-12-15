package service

import (
	"context"
	"log/slog"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
)

// bulkPricePrefetch holds entity rows loaded once for bulk price resolution.
type bulkPricePrefetch struct {
	products        map[string]map[string]any
	variants        map[string]map[string]any
	customer        map[string]any
	missingProducts []string
	missingVariants []string
}

func (s *DefaultService) buildBulkPricePrefetch(ctx context.Context, req types.ResolveBulkPricesRequest) bulkPricePrefetch {
	pf := bulkPricePrefetch{
		products: make(map[string]map[string]any),
		variants: make(map[string]map[string]any),
	}

	productIDs := make([]any, 0)
	variantIDs := make([]any, 0)
	productSet := make(map[string]struct{})
	variantSet := make(map[string]struct{})
	for _, item := range req.Items {
		if item.ProductID != "" {
			if _, ok := productSet[item.ProductID]; !ok {
				productSet[item.ProductID] = struct{}{}
				productIDs = append(productIDs, item.ProductID)
			}
		}
		if item.VariantID != "" {
			if _, ok := variantSet[item.VariantID]; !ok {
				variantSet[item.VariantID] = struct{}{}
				variantIDs = append(variantIDs, item.VariantID)
			}
		}
	}

	const batchSize = 100
	for start := 0; start < len(productIDs); start += batchSize {
		end := start + batchSize
		if end > len(productIDs) {
			end = len(productIDs)
		}
		batch := productIDs[start:end]
		rows, _, err := s.catalogLookup.ListProductRecords(ctx, map[string]any{
			"id": map[string]any{"$in": batch},
		}, int32(len(batch)), 0)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.pricing.prefetch_products_fallback",
				logging.ErrorAttr(err),
				slog.Int("batch_size", len(batch)),
			)
			// Fall back to per-ID gets so a list-filter gap does not blank the bulk call.
			for _, rawID := range batch {
				id, _ := rawID.(string)
				if row, getErr := s.catalogLookup.GetProductRecord(ctx, id); getErr == nil && row != nil {
					pf.products[id] = row
				}
			}
			continue
		}
		for _, row := range rows {
			id, _ := row["id"].(string)
			if id != "" {
				pf.products[id] = row
			}
		}
		cachePricingCatalogRows(ctx, "Product", rows)
	}
	for id := range productSet {
		if _, ok := pf.products[id]; !ok {
			pf.missingProducts = append(pf.missingProducts, id)
		}
	}

	for start := 0; start < len(variantIDs); start += batchSize {
		end := start + batchSize
		if end > len(variantIDs) {
			end = len(variantIDs)
		}
		batch := variantIDs[start:end]
		rows, _, err := s.catalogLookup.ListVariantRecords(ctx, map[string]any{
			"id": map[string]any{"$in": batch},
		}, int32(len(batch)), 0)
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.pricing.prefetch_variants_fallback",
				logging.ErrorAttr(err),
				slog.Int("batch_size", len(batch)),
			)
			for _, rawID := range batch {
				id, _ := rawID.(string)
				if row, getErr := s.catalogLookup.GetVariantRecord(ctx, id); getErr == nil && row != nil {
					pf.variants[id] = row
				}
			}
			continue
		}
		for _, row := range rows {
			id, _ := row["id"].(string)
			if id != "" {
				pf.variants[id] = row
			}
		}
		cachePricingCatalogRows(ctx, "ProductVariant", rows)
	}
	for id := range variantSet {
		if _, ok := pf.variants[id]; !ok {
			pf.missingVariants = append(pf.missingVariants, id)
		}
	}

	customerID := req.CustomerID
	if customerID == "" {
		for _, item := range req.Items {
			if item.CustomerID != "" {
				customerID = item.CustomerID
				break
			}
		}
	}
	if customerID != "" {
		if info, err := s.customerLookup.GetCustomer(ctx, customerID); err == nil && info != nil {
			pf.customer = customerPricingRow(info)
		}
	}
	return pf
}

func (s *DefaultService) ResolveBulkPrices(
	ctx context.Context,
	req types.ResolveBulkPricesRequest,
) (*types.ResolveBulkPricesResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ResolveBulkPrices")
	defer span.End()
	return s.resolveBulkPricesWithLogic(ctx, req)
}

func (s *DefaultService) resolveBulkPricesWithLogic(
	ctx context.Context,
	req types.ResolveBulkPricesRequest,
) (*types.ResolveBulkPricesResponse, error) {
	if len(req.Items) == 0 {
		return nil, apperr.Validation("items array is required")
	}
	// One cache for the whole cart: the price lists, the company and the
	// prefetched products are read once, not once per line.
	ctx = withPricingRequestCache(ctx)
	prefetch := s.buildBulkPricePrefetch(ctx, req)
	missingProducts := make(map[string]struct{}, len(prefetch.missingProducts))
	for _, id := range prefetch.missingProducts {
		missingProducts[id] = struct{}{}
	}
	missingVariants := make(map[string]struct{}, len(prefetch.missingVariants))
	for _, id := range prefetch.missingVariants {
		missingVariants[id] = struct{}{}
	}
	results := make([]types.ResolvePriceResponse, 0, len(req.Items))
	for _, item := range req.Items {
		if item.ProductID != "" {
			if _, miss := missingProducts[item.ProductID]; miss {
				results = append(results, types.ResolvePriceResponse{
					ProductID: item.ProductID,
					VariantID: item.VariantID,
					Error:     "product not found: " + item.ProductID,
				})
				continue
			}
		}
		if item.VariantID != "" {
			if _, miss := missingVariants[item.VariantID]; miss {
				results = append(results, types.ResolvePriceResponse{
					ProductID: item.ProductID,
					VariantID: item.VariantID,
					Error:     "variant not found: " + item.VariantID,
				})
				continue
			}
		}
		if req.CustomerID != "" || item.CustomerID == "" {
			item.CustomerID = req.CustomerID
		}
		if item.CustomerGroupID == "" {
			item.CustomerGroupID = req.CustomerGroupID
		}
		item.TenantID = req.TenantID
		item.CompanyID = req.CompanyID
		if item.ActivePriceListID == nil {
			item.ActivePriceListID = req.ActivePriceListID
		}
		if item.DefaultPriceListID == "" {
			item.DefaultPriceListID = req.DefaultPriceListID
		}
		if item.Region == "" {
			item.Region = req.Region
		}
		if item.Channel == "" {
			item.Channel = req.Channel
		}

		result, err := s.resolvePriceWithLogicPrefetched(ctx, item, prefetch)
		if err != nil {
			results = append(results, types.ResolvePriceResponse{
				ProductID: item.ProductID,
				VariantID: item.VariantID,
				Error:     err.Error(),
			})
			continue
		}
		results = append(results, *result)
	}
	return &types.ResolveBulkPricesResponse{Items: results}, nil
}

func (s *DefaultService) resolvePriceWithLogicPrefetched(
	ctx context.Context,
	req types.ResolvePriceRequest,
	pf bulkPricePrefetch,
) (*types.ResolvePriceResponse, error) {
	if !pricingGraphTakesChannel(req.Channel) {
		return s.pricing.ResolvePriceWithPrefetch(ctx, req, pf)
	}
	input := buildPricingLogicInput(req)
	r := logicinvoke.Resolve(ctx, pricingResolveLogicKey, input, logicinvoke.Options{RequireFeatureFlag: true})
	if r.UsedLogic && r.Error == "" && len(r.Output) > 0 {
		if logicOut, mapErr := mapLogicOutputToResolvePrice(r.Output, req); mapErr == nil && logicOut != nil {
			applyMinPriceGuard(ctx, logicOut, req, s.productMinPrice(ctx, req.ProductID, pf.products))
			return logicOut, nil
		}
	}
	return s.pricing.ResolvePriceWithPrefetch(ctx, req, pf)
}
