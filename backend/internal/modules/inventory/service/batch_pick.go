package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// PickBatches chooses the batches of the lines that name none, earliest expiry
// first (sellableBatches). It locks nothing: the stock move that takes them
// checks them again. What one line takes is not offered to the next, and the
// batches other lines name are left to them.
func (s *DefaultService) PickBatches(ctx context.Context, items []types.StockUpdateItem) ([][]plugincaps.StockBatch, error) {
	ctx, resolved, q, err := s.companyReader(ctx)
	if err != nil {
		return nil, err
	}
	taken := map[batchRef]float64{}
	for _, item := range items {
		for _, b := range item.Batches {
			taken[batchRef{item.ProductID, b.BatchNumber}] += b.Quantity
		}
	}
	today := companyday.TodayString(ctx, s.deps.CRUD, resolved.CompanyID, time.Now())
	out := make([][]plugincaps.StockBatch, len(items))
	for i, item := range items {
		if len(item.Batches) > 0 {
			out[i] = item.Batches
			continue
		}
		tracking, err := s.trackingOf(ctx, item.ProductID, item.VariantID)
		if err != nil {
			return nil, err
		}
		if !tracking.batch || tracking.serial {
			continue
		}
		if tx := db.TxFromContext(ctx); tx != nil {
			if err := lockSellableBatches(ctx, tx, resolved, item.ProductID); err != nil {
				return nil, err
			}
		}
		batches, err := s.sellableBatches(ctx, resolved, q, batchPlace{variantID: item.VariantID, warehouseID: item.WarehouseID}, item.ProductID, today)
		if err != nil {
			return nil, err
		}
		need, have := math.Abs(item.QuantityChange), 0.0
		for _, batch := range batches {
			ref := batchRef{item.ProductID, batch.BatchNumber}
			free := money.Round(batch.Quantity-taken[ref], money.MaxDecimals)
			take := math.Min(need, free)
			have += math.Max(free, 0)
			if take <= trackingEpsilon {
				continue
			}
			out[i] = append(out[i], plugincaps.StockBatch{BatchNumber: batch.BatchNumber, Quantity: take})
			taken[ref] += take
			need = money.Round(need-take, money.MaxDecimals)
		}
		if need > trackingEpsilon {
			return nil, apperr.InsufficientStock(fmt.Sprintf("Not enough %s in a batch that can be sold: %s needed, %s there.",
				tracking.name, plainQuantity(math.Abs(item.QuantityChange)), plainQuantity(have)))
		}
	}
	return out, nil
}

func plainQuantity(quantity float64) string {
	return strconv.FormatFloat(money.Round(quantity, money.MaxDecimals), 'f', -1, 64)
}

// lockSellableBatches locks active batches of a product and their batch_stock
// rows in deterministic order when PickBatches runs inside a transaction, so
// concurrent invoices/bookings/tickets cannot pick the same batch quantity.
func lockSellableBatches(ctx context.Context, tx pgx.Tx, resolved tenant.ResolvedScope, productID string) error {
	rows, err := tx.Query(ctx, `
		SELECT id FROM batches
		 WHERE tenant_id = $1::uuid AND company_id = $2 AND product_id = $3
		   AND deleted_at IS NULL AND status = 'active' AND quantity > 0
		 ORDER BY id
		   FOR UPDATE`, resolved.TenantID, resolved.CompanyID, productID)
	if err != nil {
		return fmt.Errorf("lock sellable batches: %w", err)
	}
	batchIDs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("read locked batches: %w", err)
	}
	if len(batchIDs) == 0 {
		return nil
	}
	stockRows, err := tx.Query(ctx, `
		SELECT batch_id FROM batch_stock
		 WHERE batch_id = ANY($1)
		 ORDER BY batch_id, warehouse_id, product_variant_id
		   FOR UPDATE`, batchIDs)
	if err != nil {
		return fmt.Errorf("lock batch stock: %w", err)
	}
	stockRows.Close()
	return stockRows.Err()
}
