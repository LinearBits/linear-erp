package repository

import (
	"context"
	"fmt"

	"github.com/LinearBits/linear-erp/internal/modules/purchasing/types"
	"github.com/LinearBits/linear-erp/internal/pkg/inventorysettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (r *postgresRepository) OpenOrderQuantities(ctx context.Context, tenantID, companyID string, productIDs []string) (map[types.OpenOrderKey]float64, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT i.product_id, COALESCE(i.product_variant_id, ''), COALESCE(po.warehouse_id, ''),
			SUM(GREATEST(i.quantity - COALESCE(i.received_quantity, 0), 0))::float8
		FROM purchase_order_items i
		JOIN purchase_orders po ON po.id = i.purchase_order_id AND po.tenant_id = i.tenant_id AND po.deleted_at IS NULL
		WHERE i.tenant_id = $1 AND i.company_id = $2 AND i.deleted_at IS NULL AND i.product_id = ANY($3::text[])
			AND LOWER(COALESCE(po.status, '')) IN ('draft', 'submitted', 'approved', 'sent', 'partially_received')
		GROUP BY 1, 2, 3`, tenantID, companyID, productIDs)
	if err != nil {
		return nil, fmt.Errorf("list what is on order: %w", err)
	}
	defer rows.Close()
	out := map[types.OpenOrderKey]float64{}
	for rows.Next() {
		var key types.OpenOrderKey
		var quantity float64
		if err := rows.Scan(&key.ProductID, &key.VariantID, &key.WarehouseID, &quantity); err != nil {
			return nil, fmt.Errorf("list what is on order: %w", err)
		}
		out[key] = quantity
	}
	return out, rows.Err()
}

func (r *postgresRepository) CompaniesDraftingReorders(ctx context.Context) ([]types.CompanyRef, error) {
	// The scan spans tenants by design and reads ids only; drafting runs in
	// each company's own scope.
	ctx = tenant.BypassContext(ctx)
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT c.tenant_id::text, c.id
		FROM companies c
		JOIN tenants t ON t.id = c.tenant_id AND t.deleted_at IS NULL AND COALESCE(t.is_active, true) AND NOT COALESCE(t.archived, false)
		WHERE c.deleted_at IS NULL AND COALESCE(c.is_active, true) AND NOT COALESCE(c.archived, false) AND EXISTS (
			SELECT 1 FROM system_settings s
			WHERE s.tenant_id = c.tenant_id AND s.company_id = c.id AND s.deleted_at IS NULL
				AND s.category = $1 AND s.setting_key = $2)
		ORDER BY 1, 2`, inventorysettings.PurchasingCategory, inventorysettings.KeyAutoDraftOrders)
	if err != nil {
		return nil, fmt.Errorf("list companies that draft reorders: %w", err)
	}
	defer rows.Close()
	var out []types.CompanyRef
	for rows.Next() {
		var company types.CompanyRef
		if err := rows.Scan(&company.TenantID, &company.CompanyID); err != nil {
			return nil, fmt.Errorf("list companies that draft reorders: %w", err)
		}
		out = append(out, company)
	}
	return out, rows.Err()
}

func (r *postgresRepository) LockReorder(ctx context.Context, tenantID, companyID string) error {
	_, err := r.Querier(ctx).Exec(ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended('reorder-draft:' || $1::text || ':' || $2::text, 0))", tenantID, companyID)
	if err != nil {
		return fmt.Errorf("lock the company's reorder: %w", err)
	}
	return nil
}

func (r *postgresRepository) OrdersOfReorder(ctx context.Context, tenantID, companyID, requestID string) ([]types.DraftedOrder, bool, error) {
	rows, err := r.Querier(ctx).Query(ctx, `
		SELECT po.id, COALESCE(po.order_number, ''), COALESCE(po.supplier_id, ''), COALESCE(po.warehouse_id, ''), po.deleted_at IS NOT NULL,
			(SELECT COUNT(*) FROM purchase_order_items i WHERE i.purchase_order_id = po.id AND i.tenant_id = po.tenant_id AND i.deleted_at IS NULL)
		FROM purchase_orders po
		WHERE po.tenant_id = $1 AND po.company_id = $2 AND po.raw_payload ->> 'reorder_request_id' = $3
		ORDER BY po.order_number`, tenantID, companyID, requestID)
	if err != nil {
		return nil, false, fmt.Errorf("find the orders of a reorder: %w", err)
	}
	defer rows.Close()
	orders, ran := []types.DraftedOrder{}, false
	for rows.Next() {
		var order types.DraftedOrder
		var deleted bool
		if err := rows.Scan(&order.ID, &order.OrderNumber, &order.SupplierID, &order.WarehouseID, &deleted, &order.Lines); err != nil {
			return nil, false, fmt.Errorf("find the orders of a reorder: %w", err)
		}
		ran = true
		if !deleted {
			orders = append(orders, order)
		}
	}
	return orders, ran, rows.Err()
}
