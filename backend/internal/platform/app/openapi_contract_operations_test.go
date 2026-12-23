package app

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAPIOperationsCreateFixtures(t *testing.T, ctx context.Context, pool *pgxpool.Pool, tenantID, companyID, _ string, refs map[string]string) map[string]map[string]any {
	t.Helper()

	productID := uuid.NewString()
	warehouseID := uuid.NewString()
	purchaseOrderID := uuid.NewString()
	rmaRequestID := uuid.NewString()
	fixedAssetID := uuid.NewString()
	for _, fixture := range []struct {
		name string
		sql  string
		args []any
	}{
		{
			name: "operations product",
			sql: `INSERT INTO products (id, tenant_id, company_id, name, sku, track_inventory, is_active, is_purchasable)
				VALUES ($1, $2, $3, 'OpenAPI Operations Product', 'OAPI-OPS-PRODUCT', true, true, true)`,
			args: []any{productID, tenantID, companyID},
		},
		{
			name: "operations warehouse",
			sql: `INSERT INTO warehouses (id, tenant_id, company_id, name, code)
				VALUES ($1, $2, $3, 'OpenAPI Operations Warehouse', 'OAPI-OPS-WH')`,
			args: []any{warehouseID, tenantID, companyID},
		},
		{
			name: "operations default tax zone",
			sql: `INSERT INTO tax_zones (id, tenant_id, company_id, name, country_code, is_default)
				VALUES ($1, $2, $3, 'OpenAPI Operations Tax Zone', 'US', true)`,
			args: []any{uuid.NewString(), tenantID, companyID},
		},
		{
			name: "draft purchase order",
			sql: `INSERT INTO purchase_orders (id, tenant_id, company_id, supplier_id, order_number, currency, status)
				VALUES ($1, $2, $3, $4, 'OAPI-OPS-PO', 'USD', 'draft')`,
			args: []any{purchaseOrderID, tenantID, companyID, refs["vendor"]},
		},
		{
			name: "draft RMA request",
			sql: `INSERT INTO rma_requests (id, tenant_id, company_id, customer_id, name, request_number, reason, status)
				VALUES ($1, $2, $3, $4, 'OpenAPI Operations Return', 'OAPI-OPS-RMA', 'Inspection requested', 'draft')`,
			args: []any{rmaRequestID, tenantID, companyID, refs["customer"]},
		},
		{
			name: "fixed asset",
			sql: `INSERT INTO fixed_assets (id, tenant_id, company_id, name, asset_code, category, purchase_cost, useful_life_months, status)
				VALUES ($1, $2, $3, 'OpenAPI Operations Asset', 'OAPI-OPS-ASSET', 'equipment', 1200, 24, 'active')`,
			args: []any{fixedAssetID, tenantID, companyID},
		},
	} {
		if _, err := pool.Exec(ctx, fixture.sql, fixture.args...); err != nil {
			t.Fatalf("seed %s: %v", fixture.name, err)
		}
	}

	return map[string]map[string]any{
		"commissionentry": {
			"employee_id":       refs["employee"],
			"commission_amount": 5,
			"adjustment_reason": "OpenAPI manual commission fixture",
		},
		"stockadjustment": {
			"product_id":        productID,
			"warehouse_id":      warehouseID,
			"adjustment_type":   "add",
			"adjustment_number": "OAPI-OPS-ADJ",
			"quantity":          2,
			"reason":            "OpenAPI stock count fixture",
		},
		"purchaserequest": {
			"items": []map[string]any{{"product_id": productID, "quantity": 2}},
		},
		"purchaseorderitem": {
			"purchase_order_id": purchaseOrderID,
			"product_id":        productID,
			"quantity":          2,
			"unit_price":        5,
		},
		"rmaitem": {
			"rma_request_id": rmaRequestID,
			"product_id":     productID,
			"quantity":       1,
			"unit_price":     5,
			"condition":      "opened",
		},
		"fixedasset": {
			"name":               "OpenAPI Contract Asset",
			"asset_code":         "OAPI-CONTRACT-ASSET",
			"category":           "equipment",
			"purchase_cost":      900,
			"useful_life_months": 36,
		},
		"depreciationschedule": {
			"name":               "OpenAPI Contract Schedule",
			"asset_id":           fixedAssetID,
			"method":             "straight_line",
			"useful_life_months": 24,
		},
		"parkedorder": {
			"name":        "OpenAPI Parked Order",
			"register_id": refs["register"],
		},
	}
}
