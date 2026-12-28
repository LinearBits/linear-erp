package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const stockCountReconcileReference = "stock_count_reconcile"

type approvedCountMatch struct {
	countID        string
	countNumber    string
	hasDifferences bool
}

// isLateOfflineMovement reports whether cmd is an offline sale or return
// restock that happened before movedAt and could overlap an approved stock count.
func isLateOfflineMovement(cmd stockMutationCommand, happenedAt, movedAt time.Time) bool {
	if happenedAt.IsZero() || !happenedAt.Before(movedAt) {
		return false
	}
	return cmd.MovementType == "sale" || cmd.MovementType == "return_restock"
}

const findApprovedCountAfterSQL = `
	SELECT lc.id, COALESCE(lc.count_number, ''), l.differences IS NOT NULL
	FROM stock_count_items l
	JOIN stock_counts lc ON lc.id = l.stock_count_id AND lc.tenant_id = l.tenant_id
	WHERE lc.tenant_id = $1::uuid AND lc.company_id = $2
	  AND lc.warehouse_id = $3 AND l.product_id = $4
	  AND COALESCE(l.product_variant_id, '') = $5
	  AND lc.status = 'approved' AND lc.deleted_at IS NULL AND l.deleted_at IS NULL
	  AND (l.counted_at IS NOT NULL OR l.added IS NULL)
	  AND COALESCE(l.counted_at, lc.counted_at) >= $6
	ORDER BY COALESCE(l.counted_at, lc.counted_at) ASC, lc.approved_at ASC NULLS LAST
	LIMIT 1
`

// findApprovedCountAfter finds the earliest approved stock count line that
// observed the item's shelf at or after happenedAt.
func findApprovedCountAfter(
	ctx context.Context,
	resolved tenant.ResolvedScope,
	cmd stockMutationCommand,
	happenedAt time.Time,
) (*approvedCountMatch, error) {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil, nil
	}
	var m approvedCountMatch
	err := tx.QueryRow(ctx, findApprovedCountAfterSQL,
		resolved.TenantID, resolved.CompanyID, cmd.WarehouseID, cmd.ProductID, cmd.VariantID, happenedAt,
	).Scan(&m.countID, &m.countNumber, &m.hasDifferences)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find approved stock count after offline movement: %w", err)
	}
	return &m, nil
}

type pendingCountReconcile struct {
	countID     string
	countNumber string
	movementID  string
	line        types.StockUpdateItem
}

// buildCountReconcileMovement creates the offsetting adjustment movement that
// keeps stock_levels equal to the approved shelf count while preserving the
// offline sale/return movement and its COGS/idempotency record.
func buildCountReconcileMovement(
	resolved tenant.ResolvedScope,
	match *approvedCountMatch,
	cmd stockMutationCommand,
	orig types.StockMovement,
	movedAt time.Time,
) (types.StockMovement, pendingCountReconcile) {
	offset := -cmd.Delta
	reason := fmt.Sprintf("Reconcile offline %s after approved stock count %s", cmd.MovementType, match.countNumber)
	refID := match.countID + ":" + cmd.ReferenceID
	if cmd.ReferenceID == "" {
		refID = match.countID + ":" + orig.ID
	}
	adj := types.StockMovement{
		BaseModel: types.BaseModel{
			ID:        uuid.New().String(),
			TenantID:  resolved.TenantID,
			CompanyID: resolved.CompanyID,
			CreatedAt: movedAt,
			UpdatedAt: movedAt,
		},
		ProductID:       cmd.ProductID,
		VariantID:       cmd.VariantID,
		WarehouseID:     cmd.WarehouseID,
		MovementType:    "adjustment",
		Quantity:        offset,
		UnitCost:        orig.UnitCost,
		TotalValue:      orig.UnitCost * offset,
		Reason:          reason,
		MovedAt:         movedAt,
		ReferenceType:   stockCountReconcileReference,
		ReferenceID:     refID,
		ReferenceNumber: match.countNumber,
		ProductName:     orig.ProductName,
		WarehouseName:   orig.WarehouseName,
	}
	return adj, pendingCountReconcile{
		countID:     match.countID,
		countNumber: match.countNumber,
		movementID:  orig.ID,
		line: types.StockUpdateItem{
			ProductID:      cmd.ProductID,
			VariantID:      cmd.VariantID,
			WarehouseID:    cmd.WarehouseID,
			QuantityChange: offset,
			UnitCost:       orig.UnitCost,
		},
	}
}

func warnTrackedCountOverlap(ctx context.Context, resolved tenant.ResolvedScope, match *approvedCountMatch, cmd stockMutationCommand) {
	logging.InfraEvent(ctx, slog.LevelWarn, "inventory.offline_movement_tracked_count_overlap",
		slog.String("tenant_id", resolved.TenantID),
		slog.String("company_id", resolved.CompanyID),
		slog.String("stock_count_id", match.countID),
		slog.String("stock_count_number", match.countNumber),
		slog.String("warehouse_id", cmd.WarehouseID),
		slog.String("product_id", cmd.ProductID),
		slog.String("movement_type", cmd.MovementType),
		slog.String("reference_id", cmd.ReferenceID),
	)
}
