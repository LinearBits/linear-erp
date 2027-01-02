package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// productSupplyFacts asks the catalog for the products' buying terms, on the
// transaction carried by ctx. Without the catalog nothing can be planned.
func (s *Service) productSupplyFacts(ctx context.Context, scope tenant.ResolvedScope, productIDs []string) (map[string]plugincaps.ProductSupplyFacts, error) {
	unavailable := apperr.ServiceUnavailable("replenishment planning needs the product catalog")
	if s.deps.Registry == nil {
		return nil, unavailable
	}
	products, err := pluginkit.NewPort(s.deps.Registry, pluginkit.CatalogProductReadsCapability).Resolve(ctx)
	if errors.Is(err, plugincaps.ErrCapabilityUnavailable) {
		return nil, unavailable
	}
	if err != nil {
		return nil, fmt.Errorf("resolve the product catalog: %w", err)
	}
	facts, err := products.ProductSupplyFacts(ctx, scope.TenantID, scope.CompanyID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("read product buying terms: %w", err)
	}
	return facts, nil
}

// reorderRules is what the company's own reorder rule says about the product of
// each forecast, on its stock in the warehouses the forecast covers, by model.
// It is empty when the company has no such rule, or no inventory.
func (s *Service) reorderRules(ctx context.Context, scope tenant.ResolvedScope, models []planModel, facts map[string]plugincaps.ProductSupplyFacts) (map[string]plugincaps.ReorderAdvice, error) {
	inventory, ok, err := pluginkit.ResolveOptional(ctx, s.deps.Registry, pluginkit.InventoryReorderCapability)
	if err != nil || !ok {
		return nil, err
	}
	items := map[string][]plugincaps.StockedItem{}
	planned := map[string][]planModel{}
	for _, m := range models {
		f, ok := facts[m.productID]
		if !ok {
			continue
		}
		planned[m.warehouseID] = append(planned[m.warehouseID], m)
		items[m.warehouseID] = append(items[m.warehouseID], plugincaps.StockedItem{
			ProductID: m.productID, Name: f.Name, SKU: f.SKU, Threshold: strconv.FormatFloat(f.ReorderLevel, 'f', -1, 64),
			ReorderQuantity: f.ReorderQuantity, MaxStockLevel: f.MaxStockLevel, UnitCost: f.UnitCost, LeadTimeDays: f.LeadTimeDays,
		})
	}
	out := map[string]plugincaps.ReorderAdvice{}
	for warehouseID, asked := range items {
		q := plugincaps.ReorderQuery{TenantID: scope.TenantID, CompanyID: scope.CompanyID}
		if warehouseID != "" {
			q.WarehouseIDs, q.Restricted = []string{warehouseID}, true
		}
		advice, err := inventory.ReorderAdvice(ctx, q, asked)
		if err != nil {
			return nil, fmt.Errorf("ask the reorder rule for the plan: %w", err)
		}
		if advice == nil {
			return nil, nil
		}
		for i, m := range planned[warehouseID] {
			out[m.id] = advice[i]
		}
	}
	return out, nil
}

// predictionsOfModel joins a model's predictions to it: only those made for
// the product and warehouse the model names now. A model edited after it was
// trained keeps predictions of what it forecast before.
const predictionsOfModel = `forecast_predictions p
	JOIN forecast_models m ON m.id = p.model_id AND m.tenant_id = p.tenant_id AND m.company_id = p.company_id
		AND m.product_id = p.product_id AND m.warehouse_id IS NOT DISTINCT FROM p.warehouse_id`

// loadPlanModels reads the company's published forecasts (for one warehouse
// when warehouseID is set) with their predictions in period order. A forecast
// without predictions for its product and warehouse cannot be planned: it is
// left out and counted in outdated.
func loadPlanModels(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, warehouseID string) (models []planModel, outdated int, truncated bool, err error) {
	rows, err := q.Query(ctx, `SELECT id, COALESCE(name, ''), product_id, COALESCE(warehouse_id, ''), period,
			(fit_summary->>'sigma')::float8
		FROM forecast_models
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
		  AND COALESCE(archived, false) = false AND status = $3
		  AND ($4::text IS NULL OR warehouse_id = $4)
		ORDER BY name, id
		LIMIT $5`,
		scope.TenantID, scope.CompanyID, StatusPublished, nullableString(warehouseID), maxPlanModels+1)
	if err != nil {
		return nil, 0, false, fmt.Errorf("load published forecasts: %w", err)
	}
	for rows.Next() {
		var m planModel
		if err := rows.Scan(&m.id, &m.name, &m.productID, &m.warehouseID, &m.period, &m.sigma); err != nil {
			rows.Close()
			return nil, 0, false, fmt.Errorf("scan published forecast: %w", err)
		}
		models = append(models, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, false, fmt.Errorf("load published forecasts: %w", err)
	}
	truncated = len(models) > maxPlanModels
	if truncated {
		models = models[:maxPlanModels]
	}
	if len(models) == 0 {
		return nil, 0, false, nil
	}
	index := make(map[string]int, len(models))
	ids := make([]string, len(models))
	for i, m := range models {
		index[m.id] = i
		ids[i] = m.id
	}
	predictions, err := q.Query(ctx, `SELECT p.model_id, p.period_start, p.period_end, p.predicted_value::float8
		FROM `+predictionsOfModel+`
		WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.deleted_at IS NULL AND p.model_id = ANY($3::text[])
		ORDER BY p.model_id, p.period_start`,
		scope.TenantID, scope.CompanyID, ids)
	if err != nil {
		return nil, 0, false, fmt.Errorf("load forecast predictions: %w", err)
	}
	defer predictions.Close()
	for predictions.Next() {
		var modelID string
		var p PlanPeriod
		if err := predictions.Scan(&modelID, &p.Start, &p.End, &p.Demand); err != nil {
			return nil, 0, false, fmt.Errorf("scan forecast prediction: %w", err)
		}
		p.Start, p.End = utcDay(p.Start), utcDay(p.End)
		if i, ok := index[modelID]; ok {
			models[i].periods = append(models[i].periods, p)
		}
	}
	if err := predictions.Err(); err != nil {
		return nil, 0, false, fmt.Errorf("load forecast predictions: %w", err)
	}
	planned := models[:0]
	for _, m := range models {
		if len(m.periods) == 0 {
			outdated++
			continue
		}
		planned = append(planned, m)
	}
	return planned, outdated, truncated, nil
}

// loadWarehouseRates reads the mean daily demand every published warehouse
// forecast of the products predicts: what receiptShares divides the products'
// open orders by. It reads all of a product's warehouse forecasts whichever
// warehouse the plan is for, so a plan of one warehouse counts the same share
// as a plan of all of them.
func loadWarehouseRates(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, productIDs []string) ([]forecastRate, error) {
	rows, err := q.Query(ctx, `SELECT m.id, m.product_id, m.warehouse_id,
			(SUM(p.predicted_value) / NULLIF(SUM(p.period_end - p.period_start + 1), 0))::float8
		FROM `+predictionsOfModel+`
		WHERE p.tenant_id = $1::uuid AND p.company_id = $2 AND p.deleted_at IS NULL
		  AND m.deleted_at IS NULL AND COALESCE(m.archived, false) = false AND m.status = $3
		  AND m.warehouse_id IS NOT NULL AND m.product_id = ANY($4::text[])
		GROUP BY 1, 2, 3`,
		scope.TenantID, scope.CompanyID, StatusPublished, productIDs)
	if err != nil {
		return nil, fmt.Errorf("load warehouse forecasts for the plan: %w", err)
	}
	defer rows.Close()
	var out []forecastRate
	for rows.Next() {
		var r forecastRate
		var daily *float64
		if err := rows.Scan(&r.modelID, &r.productID, &r.warehouseID, &daily); err != nil {
			return nil, fmt.Errorf("scan warehouse forecast for the plan: %w", err)
		}
		if daily != nil {
			r.daily = *daily
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load warehouse forecasts for the plan: %w", err)
	}
	return out, nil
}

func loadPlanStock(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, productIDs []string) ([]stockRow, error) {
	rows, err := q.Query(ctx, `SELECT product_id, COALESCE(warehouse_id, ''),
			COALESCE(SUM(quantity_on_hand), 0)::float8, COALESCE(SUM(quantity_reserved), 0)::float8
		FROM stock_levels
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL AND product_id = ANY($3::text[])
		GROUP BY 1, 2`,
		scope.TenantID, scope.CompanyID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("load stock for the plan: %w", err)
	}
	defer rows.Close()
	var out []stockRow
	for rows.Next() {
		var r stockRow
		if err := rows.Scan(&r.productID, &r.warehouseID, &r.onHand, &r.reserved); err != nil {
			return nil, fmt.Errorf("scan stock for the plan: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load stock for the plan: %w", err)
	}
	return out, nil
}

// loadPlanReceipts reads what open purchase orders still owe for the
// products, with the company-local day each order is expected, and what
// shipped transfers bring: that has left one warehouse and is in none, and
// counts as arriving today.
func loadPlanReceipts(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, productIDs []string, loc *time.Location, today time.Time) ([]receiptRow, error) {
	rows, err := q.Query(ctx, `SELECT i.product_id, COALESCE(o.warehouse_id, ''),
			(i.quantity - COALESCE(i.received_quantity, 0))::float8,
			o.expected_at
		FROM purchase_order_items i
		JOIN purchase_orders o ON o.id = i.purchase_order_id
			AND o.tenant_id = i.tenant_id AND o.company_id = i.company_id
		WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.product_id = ANY($3::text[])
		  AND i.deleted_at IS NULL AND o.deleted_at IS NULL
		  AND o.status = ANY($4::text[])
		  AND i.quantity > COALESCE(i.received_quantity, 0)
		UNION ALL
		SELECT i.product_id, COALESCE(t.to_warehouse_id, ''), (i.quantity - COALESCE(i.received_quantity, 0))::float8, $5::date
		FROM stock_transfer_items i
		JOIN stock_transfers t ON t.id = i.stock_transfer_id
			AND t.tenant_id = i.tenant_id AND t.company_id = i.company_id
		WHERE i.tenant_id = $1::uuid AND i.company_id = $2 AND i.product_id = ANY($3::text[])
		  AND i.deleted_at IS NULL AND t.deleted_at IS NULL AND t.status = 'in_transit'
		  AND i.quantity > COALESCE(i.received_quantity, 0)`,
		scope.TenantID, scope.CompanyID, productIDs, incomingOrderStatuses, today)
	if err != nil {
		return nil, fmt.Errorf("load open purchase orders for the plan: %w", err)
	}
	defer rows.Close()
	var out []receiptRow
	for rows.Next() {
		var r receiptRow
		var due *time.Time
		if err := rows.Scan(&r.productID, &r.warehouseID, &r.Quantity, &due); err != nil {
			return nil, fmt.Errorf("scan open purchase order for the plan: %w", err)
		}
		if due != nil {
			r.Due = companyday.OfDocument(*due, loc)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("load open purchase orders for the plan: %w", err)
	}
	return out, nil
}

// utcDay is the calendar date of t at midnight UTC.
func utcDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}
