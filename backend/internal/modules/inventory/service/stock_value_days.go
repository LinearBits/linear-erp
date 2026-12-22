package service

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// stockPlace is a product or variant in one warehouse.
type stockPlace struct{ productID, variantID, warehouseID string }

// stockPosition is what a place held at the end of a day. costed is false when
// no cost was recorded with it.
type stockPosition struct {
	quantity, unitCost float64
	account            string
	costed             bool
}

// heldStockSQL is what every place held at $3: what it holds now without what
// moved since.
const heldStockSQL = `
	WITH later AS (
		SELECT product_id, COALESCE(product_variant_id, '') AS variant_id, warehouse_id, SUM(quantity) AS quantity
		FROM stock_movements
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL AND moved_at >= $3
			AND product_id IS NOT NULL AND warehouse_id IS NOT NULL
		GROUP BY 1, 2, 3
	), held AS (
		SELECT product_id, COALESCE(product_variant_id, '') AS variant_id, warehouse_id, quantity_on_hand AS quantity
		FROM stock_levels
		WHERE tenant_id = $1::uuid AND company_id = $2 AND deleted_at IS NULL
			AND product_id IS NOT NULL AND warehouse_id IS NOT NULL
	)
	SELECT product_id, variant_id, warehouse_id, (COALESCE(held.quantity, 0) - COALESCE(later.quantity, 0))::float8
	FROM held FULL JOIN later USING (product_id, variant_id, warehouse_id)`

// recordedStockSQL is the position recorded for day $3: the latest row of each
// place up to it.
const recordedStockSQL = `
	SELECT DISTINCT ON (product_id, product_variant_id, warehouse_id)
		product_id, COALESCE(product_variant_id, '') AS variant_id, warehouse_id,
		quantity, unit_cost, inventory_account
	FROM stock_value_positions
	WHERE tenant_id = $1::uuid AND company_id = $2 AND snapshot_date <= $3::date
	ORDER BY product_id, product_variant_id, warehouse_id, snapshot_date DESC`

func heldStock(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, at time.Time) (map[stockPlace]stockPosition, error) {
	rows, err := q.Query(ctx, heldStockSQL, scope.TenantID, scope.CompanyID, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[stockPlace]stockPosition{}
	for rows.Next() {
		var place stockPlace
		var position stockPosition
		if err := rows.Scan(&place.productID, &place.variantID, &place.warehouseID, &position.quantity); err != nil {
			return nil, err
		}
		position.quantity = roundScale4(position.quantity)
		out[place] = position
	}
	return out, rows.Err()
}

func roundScale4(v float64) float64 { return math.Round(v*10000) / 10000 }

// startOfDay is the first moment of the calendar date (a UTC midnight, see
// companyday.Date) in loc.
func startOfDay(date time.Time, loc *time.Location) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
}

// RecordStockValueDay records what the company's stock was worth when its last
// day ended, unless that is already recorded, and reports whether it did. Only
// places that changed since their last recorded position get a new one.
func (s *DefaultService) RecordStockValueDay(ctx context.Context, now time.Time) (bool, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return false, err
	}
	if resolved.CompanyID == "" {
		return false, apperr.BadRequest("company scope is required: select a company first")
	}
	loc := companyday.Location(ctx, s.deps.CRUD, resolved.CompanyID)
	today := companyday.Date(now, loc)
	day := today.AddDate(0, 0, -1)
	recorded := false
	err = s.withTx(ctx, func(ctx context.Context, _ db.Tx) error {
		tx := db.TxFromContext(ctx)
		if tx == nil {
			return apperr.Internal("record stock value day: no transaction", nil)
		}
		recorded = false
		tag, err := tx.Exec(ctx, `INSERT INTO stock_value_days (tenant_id, company_id, snapshot_date, taken_at)
			VALUES ($1::uuid, $2, $3::date, statement_timestamp())
			ON CONFLICT (tenant_id, company_id, snapshot_date) DO NOTHING`, resolved.TenantID, resolved.CompanyID, day)
		if err != nil {
			return fmt.Errorf("record stock value day: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		recorded = true
		return s.recordStockPositions(ctx, tx, resolved, day, startOfDay(today, loc))
	})
	return recorded && err == nil, err
}

func (s *DefaultService) recordStockPositions(ctx context.Context, tx db.DBTX, resolved tenant.ResolvedScope, day, ended time.Time) error {
	held, err := heldStock(ctx, tx, resolved, ended)
	if err != nil {
		return fmt.Errorf("read stock at the end of the day: %w", err)
	}
	last, err := recordedStock(ctx, tx, resolved, day)
	if err != nil {
		return fmt.Errorf("read recorded stock value: %w", err)
	}
	for place, position := range last {
		if _, ok := held[place]; !ok && position.quantity != 0 {
			held[place] = stockPosition{}
		}
	}
	facts, err := loadStockValueFacts(ctx, s.Repo(), resolved, productsOf(held))
	if err != nil {
		return err
	}
	var products, variants, warehouses, accounts []string
	var quantities, costs []float64
	for place, position := range held {
		before := last[place]
		if position.quantity == 0 && before.quantity == 0 {
			continue
		}
		cost, account := roundScale4(facts.unitCost(place.productID, place.variantID)), facts.account(place.productID)
		if position.quantity == before.quantity && cost == before.unitCost && account == before.account {
			continue
		}
		products, variants, warehouses = append(products, place.productID), append(variants, place.variantID), append(warehouses, place.warehouseID)
		quantities, costs, accounts = append(quantities, position.quantity), append(costs, cost), append(accounts, account)
	}
	if len(products) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_value_positions (tenant_id, company_id, snapshot_date, product_id, product_variant_id, warehouse_id, quantity, unit_cost, inventory_account)
		SELECT $1::uuid, $2, $3::date, p.product_id, NULLIF(p.variant_id, ''), p.warehouse_id, p.quantity::numeric, p.unit_cost::numeric, p.account
		FROM unnest($4::text[], $5::text[], $6::text[], $7::float8[], $8::float8[], $9::text[]) AS p(product_id, variant_id, warehouse_id, quantity, unit_cost, account)`,
		resolved.TenantID, resolved.CompanyID, day, products, variants, warehouses, quantities, costs, accounts); err != nil {
		return fmt.Errorf("record stock positions: %w", err)
	}
	return nil
}

func recordedStock(ctx context.Context, q db.DBTX, scope tenant.ResolvedScope, day time.Time) (map[stockPlace]stockPosition, error) {
	rows, err := q.Query(ctx, `SELECT product_id, variant_id, warehouse_id, quantity::float8, unit_cost::float8, inventory_account
		FROM (`+recordedStockSQL+`) recorded`, scope.TenantID, scope.CompanyID, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[stockPlace]stockPosition{}
	for rows.Next() {
		var place stockPlace
		position := stockPosition{costed: true}
		if err := rows.Scan(&place.productID, &place.variantID, &place.warehouseID, &position.quantity, &position.unitCost, &position.account); err != nil {
			return nil, err
		}
		out[place] = position
	}
	return out, rows.Err()
}

func productsOf(positions map[stockPlace]stockPosition) []string {
	seen := make(map[string]bool, len(positions))
	ids := make([]string, 0, len(positions))
	for place := range positions {
		if !seen[place.productID] {
			seen[place.productID] = true
			ids = append(ids, place.productID)
		}
	}
	return ids
}

// stockValueFacts are the names, average costs and inventory accounts of
// products and variants, deleted ones included: stock can outlive its product.
type stockValueFacts struct {
	averageCosts
	names, variantNames map[string]string
	accounts            map[string]string
	deleted             map[string]bool
}

func (f stockValueFacts) account(productID string) string {
	if account := f.accounts[productID]; account != "" {
		return account
	}
	return plugincaps.InventoryAccount
}

func (f stockValueFacts) name(productID, variantID string) string {
	if name := f.variantNames[variantID]; name != "" {
		return name
	}
	return f.names[productID]
}

func loadStockValueFacts(ctx context.Context, repo plugincaps.CRUDPort, scope tenant.ResolvedScope, productIDs []string) (stockValueFacts, error) {
	facts := stockValueFacts{
		averageCosts: averageCosts{product: make(map[string]float64, len(productIDs)), variant: map[string]float64{}},
		names:        make(map[string]string, len(productIDs)), variantNames: map[string]string{},
		accounts: make(map[string]string, len(productIDs)), deleted: map[string]bool{},
	}
	owner := map[string]any{"tenant_id": scope.TenantID, "company_id": scope.CompanyID, "include_deleted": true}
	for start := 0; start < len(productIDs); start += valuationIDChunk {
		chunk := productIDs[start:min(start+valuationIDChunk, len(productIDs))]
		filters := withArchived(withFilter(owner, "id", map[string]any{"$in": chunk}))
		filters["__fields"] = []string{"id", "name", "cost_price", "inventory_account", "deleted_at"}
		products, err := listAllRows(ctx, repo, "Product", filters)
		if err != nil {
			return facts, err
		}
		for _, row := range products {
			id := conv.AsString(row["id"])
			cost, present, err := storedAverageCost(row["cost_price"])
			if err != nil {
				return facts, err
			}
			if present {
				facts.product[id] = cost
			}
			facts.names[id] = conv.AsString(row["name"])
			facts.deleted[id] = conv.AsString(row["deleted_at"]) != ""
			if account, ok := plugincaps.NormalizeInventoryAccount(conv.AsString(row["inventory_account"])); ok {
				facts.accounts[id] = account
			}
		}
		filters = withArchivedVariant(withFilter(owner, "product_id", map[string]any{"$in": chunk}))
		filters["__fields"] = []string{"id", "name", "cost_price"}
		variants, err := listAllRows(ctx, repo, "ProductVariant", filters)
		if err != nil {
			return facts, err
		}
		for _, row := range variants {
			id := conv.AsString(row["id"])
			cost, present, err := storedAverageCost(row["cost_price"])
			if err != nil {
				return facts, err
			}
			if present {
				facts.variant[id] = cost
			}
			facts.variantNames[id] = conv.AsString(row["name"])
		}
	}
	return facts, nil
}
