package pos

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// NewRegistersPort returns the pos.registers capability over pool. Queries
// run on the transaction carried by ctx, when there is one.
func NewRegistersPort(pool db.Pool) plugincaps.POSRegistersPort {
	return &registersPort{pool: pool}
}

type registersPort struct {
	pool db.Pool
}

func (p *registersPort) RegisterWarehouse(ctx context.Context, tenantID, companyID, registerID string) (string, bool, error) {
	if p == nil || p.pool == nil {
		return "", false, nil
	}
	var warehouseID string
	err := postgres.Querier(ctx, p.pool).QueryRow(ctx, `SELECT COALESCE(warehouse_id, '') FROM registers
		WHERE id = $1 AND tenant_id::text = $2 AND company_id = $3 AND deleted_at IS NULL`,
		registerID, tenantID, companyID).Scan(&warehouseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return warehouseID, true, nil
}

func (p *registersPort) RegistersIn(ctx context.Context, tenantID, companyID string, warehouseIDs []string) ([]string, error) {
	if p == nil || p.pool == nil || len(warehouseIDs) == 0 {
		return nil, nil
	}
	rows, err := postgres.Querier(ctx, p.pool).Query(ctx, `SELECT id FROM registers
		WHERE tenant_id::text = $1 AND company_id = $2 AND warehouse_id = ANY($3::text[]) AND deleted_at IS NULL`,
		tenantID, companyID, warehouseIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
