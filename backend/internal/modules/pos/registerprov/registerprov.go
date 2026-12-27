// Package registerprov gives a new company its first register and counts a
// workspace's registers (pos.provisioning).
package registerprov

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

// Port inserts a new company's first register, closed, in the transaction
// that creates the company, and counts the registers in use for the plan.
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
	registerID := uuid.NewString()
	var register map[string]any
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `
		INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, code, register_number, status, current_balance, is_active, created_by_id, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), 'Register 1', 'REG-01', 'REG-01', 'closed', 0, true, NULLIF($5, ''), NOW(), NOW())
		RETURNING to_jsonb(registers)`,
		registerID, company.TenantID, company.CompanyID, warehouseID, company.CreatedBy,
	).Scan(&register)
	if err != nil {
		return fmt.Errorf("seed default register: %w", err)
	}
	// It comes with the company, which was judged itself.
	return crud.PublishCreated(rulehooks.Settled(tenant.WithRowScope(ctx, register)), "Register", registerID, register)
}

// TillsByCompany implements plugincaps.RegisterProvisioningPort.
func (p *Port) TillsByCompany(ctx context.Context, tenantID, exceptID string) (map[string]int, error) {
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `
		SELECT company_id, count(*)
		  FROM registers
		 WHERE tenant_id = $1::uuid AND id <> $2 AND deleted_at IS NULL AND is_active AND NOT archived
		 GROUP BY company_id`, tenantID, exceptID)
	if err != nil {
		return nil, fmt.Errorf("count registers: %w", err)
	}
	defer rows.Close()
	tills := map[string]int{}
	for rows.Next() {
		var company string
		var n int
		if err := rows.Scan(&company, &n); err != nil {
			return nil, fmt.Errorf("count registers: %w", err)
		}
		tills[company] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("count registers: %w", err)
	}
	return tills, nil
}
