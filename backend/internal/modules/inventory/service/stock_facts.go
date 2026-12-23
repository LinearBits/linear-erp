package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// StockFactsSource resolves catalog's product facts (catalog.stock_facts) for
// one call; ok is false when catalog is not available to the tenant in ctx.
type StockFactsSource func(ctx context.Context) (port plugincaps.CatalogStockFactsPort, ok bool, err error)

// stockFacts resolves catalog.stock_facts for one call.
func (s *DefaultService) stockFacts(ctx context.Context) (plugincaps.CatalogStockFactsPort, bool, error) {
	return pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.CatalogStockFactsCapability)
}

// productCensus is catalog's count of the company's live products, and the
// ones that track inventory. Without catalog there are none.
func (s *DefaultService) productCensus(ctx context.Context, tenantID, companyID string) (plugincaps.ProductCensus, error) {
	catalog, ok, err := s.stockFacts(ctx)
	if err != nil || !ok {
		return plugincaps.ProductCensus{}, err
	}
	return catalog.ProductCensus(ctx, tenantID, companyID)
}

// productLabels names products in a report (catalog.stock_facts). Without
// catalog, or for a product catalog does not have, the labels are empty.
func (s *DefaultService) productLabels(ctx context.Context, tenantID string, productIDs []string) (map[string]plugincaps.ProductLabel, error) {
	catalog, ok, err := s.stockFacts(ctx)
	if err != nil || !ok {
		return nil, err
	}
	return catalog.ProductLabels(ctx, tenantID, productIDs)
}

// productParts is what the products are made of (catalog.stock_facts). Without
// catalog none is known.
func (s *DefaultService) productParts(ctx context.Context, tenantID, companyID string, productIDs []string) (plugincaps.ProductPartLists, error) {
	catalog, ok, err := s.stockFacts(ctx)
	if err != nil || !ok {
		return nil, err
	}
	return catalog.ProductParts(ctx, tenantID, companyID, productIDs)
}

// madeAheadItems are the products kept in stock that have a list of parts
// (catalog.stock_facts). Without catalog there are none.
func (s *DefaultService) madeAheadItems(ctx context.Context, tenantID, companyID, search string, limit int) ([]plugincaps.MadeAheadItem, error) {
	catalog, ok, err := s.stockFacts(ctx)
	if err != nil || !ok {
		return nil, err
	}
	return catalog.MadeAheadItems(ctx, tenantID, companyID, search, limit)
}

// StockedItems is catalog's sellable stock items of the company with their own
// reorder thresholds (catalog.stock_facts), the items the low-stock rule
// checks. Without catalog (facts nil or catalog not available to the tenant)
// there are none, so nothing is low stock.
func StockedItems(ctx context.Context, facts StockFactsSource, tenantID, companyID string) ([]plugincaps.StockedItem, error) {
	if facts == nil {
		return nil, nil
	}
	catalog, ok, err := facts(ctx)
	if err != nil || !ok {
		return nil, err
	}
	return catalog.StockedItems(ctx, tenantID, companyID)
}

// LowStockItemsParam is items as the jsonb parameter of
// productfields.LowStockItemsCTE: [] when there are none, never null, which
// jsonb_to_recordset would refuse.
func LowStockItemsParam(items []plugincaps.StockedItem) (string, error) {
	if items == nil {
		items = []plugincaps.StockedItem{}
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return "", fmt.Errorf("encode stocked items: %w", err)
	}
	return string(raw), nil
}
