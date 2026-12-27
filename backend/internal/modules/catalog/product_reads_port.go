package catalog

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NewProductReadsPort returns the catalog.product_reads capability over pool.
// Queries run on the transaction carried by ctx, when there is one.
func NewProductReadsPort(pool db.Pool) plugincaps.CatalogProductReadsPort {
	return &productReadsPort{pool: pool}
}

type productReadsPort struct {
	pool db.Pool
}

func (p *productReadsPort) ready() bool { return p != nil && p.pool != nil }

func (p *productReadsPort) ProductInCompany(ctx context.Context, tenantID, companyID, productID string) (bool, error) {
	if !p.ready() {
		return false, nil
	}
	var ok bool
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM products WHERE id = $1 AND tenant_id = $2::uuid AND company_id = $3 AND deleted_at IS NULL)`,
		productID, tenantID, companyID).Scan(&ok)
	return ok, err
}

func (p *productReadsPort) ProductInventoryClasses(ctx context.Context, tenantID, companyID string, productIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(productIDs))
	ids := make([]string, 0, len(productIDs))
	for _, id := range productIDs {
		if _, seen := out[id]; seen {
			continue
		}
		out[id] = plugincaps.InventoryAccount
		ids = append(ids, id)
	}
	if len(ids) == 0 || !p.ready() {
		return out, nil
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT p.id, COALESCE(p.inventory_account, $4)
		FROM products p
		WHERE p.id = ANY($3::text[]) AND p.tenant_id = $1::uuid AND p.company_id = $2`,
		tenantID, companyID, ids, plugincaps.InventoryAccount)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, class string
		if err := rows.Scan(&id, &class); err != nil {
			return nil, err
		}
		out[id] = class
	}
	return out, rows.Err()
}

func (p *productReadsPort) ProductIDsInScope(ctx context.Context, tenantID, companyID string, scope plugincaps.RowScope) ([]string, error) {
	scopeSQL, scopeArgs, err := scope.SQLPredicates("p", 3)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if !p.ready() {
		return ids, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT p.id FROM products p
		WHERE p.tenant_id = $1 AND p.company_id = $2 AND p.deleted_at IS NULL`+scopeSQL,
		append([]any{tenantID, companyID}, scopeArgs...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (p *productReadsPort) ProductSupplyFacts(ctx context.Context, tenantID, companyID string, productIDs []string) (map[string]plugincaps.ProductSupplyFacts, error) {
	out := make(map[string]plugincaps.ProductSupplyFacts, len(productIDs))
	if len(productIDs) == 0 || !p.ready() {
		return out, nil
	}
	ctx = postgres.ReadQueryCtx(ctx, p.pool)
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT p.id, COALESCE(p.name, ''), COALESCE(p.sku, ''), COALESCE(p.supplier_id, ''),
			GREATEST(COALESCE(p.lead_time_days, 0), 0),
			GREATEST(COALESCE(p.reorder_quantity, 0), 0)::float8,
			GREATEST(COALESCE(p.max_stock_level, 0), 0)::float8,
			GREATEST(COALESCE(NULLIF(p.reorder_level, 0), p.min_stock_level, 0), 0)::float8,
			GREATEST(COALESCE(p.cost_price, 0), 0)::float8
		FROM products p
		WHERE p.id = ANY($3::text[]) AND p.tenant_id = $1::uuid AND p.company_id = $2 AND p.deleted_at IS NULL`,
		tenantID, companyID, productIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var f plugincaps.ProductSupplyFacts
		if err := rows.Scan(&id, &f.Name, &f.SKU, &f.SupplierID, &f.LeadTimeDays, &f.ReorderQuantity, &f.MaxStockLevel, &f.ReorderLevel, &f.UnitCost); err != nil {
			return nil, err
		}
		out[id] = f
	}
	return out, rows.Err()
}
