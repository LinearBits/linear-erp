package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/LinearBits/linear-bits/shared/safe"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) loadPosInitData(
	ctx context.Context,
	mode posInitMode,
	resolved tenant.ResolvedScope,
	query posInitQuery,
	payload *types.PosInitPayload,
) error {
	collector := &posInitCollector{payload: payload}
	g, _ := safe.NewErrGroup(ctx)

	if mode.loadsEssential() {
		g.Go("pos.init.products", func(gctx context.Context) error { return s.loadPosProducts(gctx, resolved, query, collector) })
		g.Go("pos.init.categories", func(gctx context.Context) error { return s.loadEntity(gctx, query, collector, posInitCategoryFetch) })
		// Variants are bulk-loaded only outside paginated mode; otherwise they
		// are fetched on-demand per product via getProductVariants.
		if !query.paginated {
			g.Go("pos.init.variants", func(gctx context.Context) error { return s.loadEntity(gctx, query, collector, posInitVariantFetch) })
		}
	}
	if mode.loadsSecondary() {
		for _, fetch := range posInitSecondaryFetches {
			g.Go("pos.init."+fetch.key, func(gctx context.Context) error { return s.loadEntity(gctx, query, collector, fetch) })
		}
	}

	return g.Wait()
}

func (s *DefaultService) loadEntity(
	ctx context.Context,
	query posInitQuery,
	collector *posInitCollector,
	fetch posEntityFetch,
) error {
	var items []map[string]any
	var err error
	switch fetch.key {
	case "categories":
		items, err = s.catalogLookup.ListCategories(ctx, fetch.limit)
	case "variants":
		items, err = s.catalogLookup.ListVariants(ctx, fetch.limit)
	case "customers":
		items, err = s.customerLookup.ListCustomers(ctx, fetch.limit)
	case "brands":
		items, err = s.catalogLookup.ListBrands(ctx, fetch.limit)
	case "priceLists":
		items, err = s.salesPromotions.ListPriceLists(ctx, fetch.limit)
	case "promotions":
		items, err = s.salesPromotions.ListPromotions(ctx, fetch.limit)
	case "coupons":
		items, err = s.salesPromotions.ListCoupons(ctx, fetch.limit)
	default:
		items, err = s.Repo().ListData(ctx, fetch.entity, query.scopeFilters, int32(fetch.limit), 0)
	}
	if err != nil {
		if fetch.optional() {
			// Promotions and coupons are an add-on to the till: a failure in the
			// promotions module must never stop the POS from starting.
			logging.InfraEvent(
				ctx, slog.LevelWarn, "pos.init_data."+fetch.step[5:]+"_failed_continuing",
				logging.ErrorAttr(err),
				slog.String("operation", "GetPosInitData"),
				slog.String("step", fetch.step),
			)
			return nil
		}
		return logging.LogInfraErrorAndReturn(
			ctx,
			"pos.init_data."+fetch.step[5:]+"_failed",
			"GetPosInitData",
			fetch.step,
			err,
		)
	}
	if err := collector.setList(ctx, fetch.key, items); err != nil && !fetch.optional() {
		return err
	}
	return nil
}

// loadPosProducts dispatches product loading to the matching strategy:
// frequent-products query, server-side search/filter, or a plain scoped list.
func (s *DefaultService) loadPosProducts(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	query posInitQuery,
	collector *posInitCollector,
) error {
	switch {
	case query.categoryID == "frequent":
		return s.loadFrequentProducts(ctx, resolved, query, collector)
	case query.search != "" || query.categoryID != "" || query.brandID != "":
		return s.loadFilteredProducts(ctx, resolved, query, collector)
	default:
		return s.loadScopedProducts(ctx, query, collector)
	}
}

func (s *DefaultService) loadFrequentProducts(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	query posInitQuery,
	collector *posInitCollector,
) error {
	items, total, err := s.posRepo.ListFrequentProducts(ctx, resolved.TenantID, resolved.CompanyID, query.res.Size, query.res.Offset)
	if err != nil {
		return logging.LogInfraErrorAndReturn(
			ctx,
			"pos.init_data.frequent_products_failed",
			"GetPosInitData",
			"list_frequent_products",
			err,
		)
	}

	return collector.setProducts(ctx, items, total, int64(query.res.Offset)+int64(len(items)) < total)
}

func (s *DefaultService) loadFilteredProducts(
	ctx context.Context,
	_ tenant.ResolvedScope,
	query posInitQuery,
	collector *posInitCollector,
) error {
	result, err := s.catalogLookup.ListProducts(ctx, plugincaps.CatalogProductsQuery{
		Search:     query.search,
		CategoryID: query.categoryID,
		BrandID:    query.brandID,
		Limit:      query.res.Size,
		Offset:     query.res.Offset,
	})
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "pos.init_data.products_search_failed", "GetPosInitData", "search_products", err)
	}

	total := result.Total
	logging.InfraEvent(
		ctx, slog.LevelInfo, "pos.init_data.products_fetched",
		slog.String("operation", "GetPosInitData"),
		slog.String("mode", "search"),
		slog.Int("count", len(result.Items)),
		slog.Int64("total", total),
	)

	return collector.setProducts(ctx, result.Items, total, int64(query.res.Offset)+int64(len(result.Items)) < total)
}

func (s *DefaultService) loadScopedProducts(
	ctx context.Context,
	query posInitQuery,
	collector *posInitCollector,
) error {
	result, err := s.catalogLookup.ListProducts(ctx, plugincaps.CatalogProductsQuery{
		Limit:  query.res.Size,
		Offset: query.res.Offset,
	})
	if err != nil {
		return logging.LogInfraErrorAndReturn(ctx, "pos.init_data.products_failed", "GetPosInitData", "list_products", err)
	}

	logging.InfraEvent(
		ctx, slog.LevelInfo, "pos.init_data.products_fetched",
		slog.String("operation", "GetPosInitData"),
		slog.Int("count", len(result.Items)),
		slog.Int64("total", result.Total),
	)

	return collector.setProducts(ctx, result.Items, result.Total, int64(query.res.Offset)+int64(len(result.Items)) < result.Total)
}

// --- logging --------------------------------------------------------------

func logPosInitStart(ctx context.Context, resolved tenant.ResolvedScope, query posInitQuery) {
	logging.InfraEvent(
		ctx, slog.LevelInfo, "pos.init_data.start",
		slog.String("operation", "GetPosInitData"),
		slog.String("tenant_id", resolved.TenantID),
		slog.String("company_id", resolved.CompanyID),
		slog.Int("page", int(query.res.Page)),
		slog.Int("size", int(query.res.Size)),
		slog.Bool("is_paginated_mode", query.paginated),
		slog.String("search", query.search),
		slog.String("category_id", query.categoryID),
	)
}

func logPosInitComplete(ctx context.Context, start time.Time, payload types.PosInitPayload) {
	elapsed := time.Since(start)
	level := slog.LevelInfo
	if elapsed > 500*time.Millisecond {
		level = slog.LevelWarn
	}
	logging.InfraEvent(
		ctx, level, "pos.init_data.complete",
		slog.String("operation", "GetPosInitData"),
		slog.Int("products", len(payload.Products)),
		slog.Int("categories", len(payload.Categories)),
		slog.Int("variants", len(payload.Variants)),
		slog.Duration("duration", elapsed),
	)
}
