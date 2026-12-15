// Package registerprov gives a new company its first register
// (pos.provisioning).
package registerprov

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Port inserts a new company's first register, closed, in the transaction
// that creates the company.
type Port struct {
	pool db.Pool
}

// New returns the pos.provisioning adapter over pool.
func New(pool db.Pool) *Port {
	return &Port{pool: pool}
}

var _ plugincaps.RegisterProvisioningPort = (*Port)(nil)

// CreateDefaultRegister implements plugincaps.RegisterProvisioningPort.
func (p *Port) CreateDefaultRegister(ctx context.Context, company plugincaps.CompanyDefaults, warehouseID string) error {
	_, err := postgres.Querier(ctx, p.pool).Exec(ctx, `
		INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, code, register_number, status, current_balance, is_active, created_by_id, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), 'Register 1', 'REG-01', 'REG-01', 'closed', 0, true, NULLIF($5, ''), NOW(), NOW())`,
		uuid.New().String(), company.TenantID, company.CompanyID, warehouseID, company.CreatedBy,
	)
	if err != nil {
		return fmt.Errorf("seed default register: %w", err)
	}
	return nil
}
