// Package warehouseprov gives a new company its main warehouse
// (inventory.provisioning).
package warehouseprov

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Port inserts a new company's main warehouse, in the transaction that
// creates the company.
type Port struct {
	pool db.Pool
}

// New returns the inventory.provisioning adapter over pool.
func New(pool db.Pool) *Port {
	return &Port{pool: pool}
}

var _ plugincaps.WarehouseProvisioningPort = (*Port)(nil)

// CreateDefaultWarehouse implements plugincaps.WarehouseProvisioningPort.
func (p *Port) CreateDefaultWarehouse(ctx context.Context, company plugincaps.CompanyDefaults) (string, error) {
	warehouseID := uuid.NewString()
	var warehouse map[string]any
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `
		INSERT INTO warehouses (id, tenant_id, company_id, name, code, warehouse_type, is_active, created_by_id, created_at, updated_at)
		VALUES ($1, $2, $3, 'Main Warehouse', 'MAIN', 'main', true, NULLIF($4, ''), NOW(), NOW())
		RETURNING to_jsonb(warehouses)`,
		warehouseID, company.TenantID, company.CompanyID, company.CreatedBy,
	).Scan(&warehouse)
	if err != nil {
		return "", fmt.Errorf("seed default warehouse: %w", err)
	}
	// It comes with the company, which was judged itself.
	return warehouseID, crud.PublishCreated(rulehooks.Settled(tenant.WithRowScope(ctx, warehouse)), "Warehouse", warehouseID, warehouse)
}
