package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *DefaultService) GetInventoryHubStats(
	ctx context.Context,
	req types.GetInventoryHubStatsRequest,
) (*types.GetInventoryHubStatsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetInventoryHubStats")
	defer span.End()
	ctx = s.ContextWithOp(ctx, "GetInventoryHubStats")

	resolved, err := tenant.ResolveScope(ctx, req.TenantID, req.CompanyID)
	if err != nil {
		return nil, err
	}

	var branches []string
	var branchLimited bool
	if held, limited := plugincaps.BranchLimit(ctx, s.auth, "stocklevel", plugincaps.ActionView); limited {
		branchLimited = true
		branches = append([]string{}, held...)
		slices.Sort(branches)
	}

	// --- Redis Caching Start ---
	var cacheKey string
	// A change of the company's own reorder rule counts at once, so its low
	// stock is not kept.
	if s.RDB() != nil && !ownReorderRule(ctx) {
		warehouseKey := req.WarehouseID
		if warehouseKey == "" {
			warehouseKey = "_all"
		}
		if branchLimited {
			warehouseKey += ":b=" + strings.Join(branches, ",")
		}
		cacheKey = fmt.Sprintf("inventory:hub_stats:%s:%s:%s", resolved.TenantID, resolved.CompanyID, warehouseKey)
		if val, err := s.RDB().Get(ctx, cacheKey).Result(); err == nil {
			var cachedStats types.GetInventoryHubStatsResponse
			if err := json.Unmarshal([]byte(val), &cachedStats); err == nil {
				logging.InfraEvent(
					ctx, slog.LevelInfo, "inventory.hub_stats.cache_hit",
					slog.String("cache_key", cacheKey),
				)
				return s.hubStatsFor(ctx, &cachedStats), nil
			}
		}
	}
	// --- Redis Caching End ---

	readCtx := pluginkit.ReadCtx(ctx)
	readPool := s.deps.ReadPool
	products, err := s.productCensus(readCtx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return nil, s.LogInfraError(ctx, "hub_stats.product_census", err)
	}
	// Catalog lists the sellable items checked for low stock; without catalog
	// there are none, so nothing is low.
	var stocked []plugincaps.StockedItem
	if readPool != nil {
		if stocked, err = StockedItems(readCtx, s.stockFacts, resolved.TenantID, resolved.CompanyID); err != nil {
			return nil, s.LogInfraError(ctx, "hub_stats.stocked_items", err)
		}
	}
	sqlStats, err := queryInventoryHubSQLStatsForBranches(readCtx, readPool, resolved.TenantID, resolved.CompanyID, req.WarehouseID, branches, products, stocked)
	if err != nil {
		return nil, s.LogInfraError(ctx, "hub_stats.sql_aggregate", err)
	}
	if sqlStats.Incomplete {
		logging.InfraEvent(ctx, slog.LevelWarn, "inventory.hub_stats.sql_unavailable",
			slog.String("company_id", resolved.CompanyID),
			slog.String("reason", "read_pool_nil"),
		)
	}

	valResp, valErr := s.valuation.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{
		TenantID:    resolved.TenantID,
		CompanyID:   resolved.CompanyID,
		WarehouseID: req.WarehouseID,
		Method:      "weighted_average",
	})

	var totalValue float64
	valuationIncomplete := false
	if valErr != nil {
		// BE-004: do not silently present TotalValue:0 as a successful valuation.
		valuationIncomplete = true
		logging.InfraEvent(ctx, slog.LevelWarn, "inventory.hub_stats.valuation_failed",
			logging.ErrorAttr(valErr),
			slog.String("company_id", resolved.CompanyID),
		)
	} else if valResp != nil {
		totalValue = valResp.TotalValuation
	}

	// The company's base currency; empty when it cannot be read.
	valuationCurrency := ""
	if code, curErr := s.financeLookup.GetBaseCurrency(ctx, resolved.CompanyID); curErr == nil {
		valuationCurrency = code
	} else {
		logging.InfraEvent(ctx, slog.LevelWarn, "inventory.hub_stats.base_currency_unavailable",
			logging.ErrorAttr(curErr),
			slog.String("company_id", resolved.CompanyID),
		)
	}

	stats := &types.GetInventoryHubStatsResponse{
		TotalProducts:       sqlStats.TotalProducts,
		LowStockCount:       sqlStats.LowStockCount,
		OutOfStockCount:     sqlStats.OutOfStockCount,
		TotalValue:          totalValue,
		ValuationCurrency:   valuationCurrency,
		ValuationIncomplete: valuationIncomplete,
		StatsIncomplete:     sqlStats.Incomplete,
	}

	// --- Redis Caching Save Start ---
	if s.RDB() != nil && cacheKey != "" {
		if data, err := json.Marshal(stats); err == nil {
			// BE-020: surface Redis Set failures instead of pretending cache saved.
			if setErr := s.RDB().Set(ctx, cacheKey, data, 5*time.Minute).Err(); setErr != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "inventory.hub_stats.cache_set_failed",
					logging.ErrorAttr(setErr),
					slog.String("cache_key", cacheKey),
				)
			} else {
				logging.InfraEvent(
					ctx, slog.LevelInfo, "inventory.hub_stats.cache_saved",
					slog.String("cache_key", cacheKey),
				)
			}
		}
	}
	// --- Redis Caching Save End ---

	return s.hubStatsFor(ctx, stats), nil
}

// hubStatsFor is the hub's stats as the caller may see them: the stock value
// is cost data, shown only to who may view inventory reports (as the
// valuation and COGS reports are), not to everyone with the stock view a
// cashier holds. The cached stats are shared, so they are copied first.
func (s *DefaultService) hubStatsFor(ctx context.Context, stats *types.GetInventoryHubStatsResponse) *types.GetInventoryHubStatsResponse {
	if s.auth == nil || (s.auth.CheckPermission(plugincaps.WithSilentPermissionCheck(ctx), "inventory_reports", plugincaps.ActionView) == nil &&
		plugincaps.SeesProductCost(ctx, s.auth)) {
		return stats
	}
	out := *stats
	out.TotalValue, out.ValuationIncomplete = 0, true
	return &out
}

func (s *DefaultService) invalidateHubStatsCache(ctx context.Context, tenantID, companyID string) {
	if s.RDB() == nil || tenantID == "" {
		return
	}
	// Stored keys include a warehouse suffix (e.g. "...:_all", "...:wh-123"). Use a
	// wildcard SCAN so all per-warehouse variants are evicted together. (race-003)
	pattern := fmt.Sprintf("inventory:hub_stats:%s:%s:*", tenantID, companyID)
	var cursor uint64
	for {
		keys, nextCursor, err := s.RDB().Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "inventory.hub_stats.cache_invalidation_scan_failed",
				logging.ErrorAttr(err),
				slog.String("pattern", pattern),
			)
			return
		}
		if len(keys) > 0 {
			if delErr := s.RDB().Del(ctx, keys...).Err(); delErr != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "inventory.hub_stats.cache_invalidation_failed",
					logging.ErrorAttr(delErr),
					slog.String("pattern", pattern),
				)
			}
		}
		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	logging.InfraEvent(ctx, slog.LevelInfo, "inventory.hub_stats.cache_invalidated",
		slog.String("pattern", pattern),
	)
}
