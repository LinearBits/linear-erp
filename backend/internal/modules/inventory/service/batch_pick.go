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
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// PickBatches chooses the batches of the lines that name none, earliest expiry
// first (sellableBatchesSQL). It locks nothing: the stock move that takes them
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
		rows, err := q.Query(ctx, sellableBatchesSQL, resolved.TenantID, resolved.CompanyID, item.ProductID, item.VariantID, item.WarehouseID, today)
		if err != nil {
			return nil, s.LogInfraError(ctx, "batch_pick.query", err)
		}
		need := math.Abs(item.QuantityChange)
		have := 0.0
		var id, number, expiry string
		var quantity, unplaced float64
		if _, err := pgx.ForEachRow(rows, []any{&id, &number, &expiry, &quantity, &unplaced}, func() error {
			ref := batchRef{item.ProductID, number}
			free := money.Round(quantity-taken[ref], money.MaxDecimals)
			take := math.Min(need, free)
			have += math.Max(free, 0)
			if take <= trackingEpsilon {
				return nil
			}
			out[i] = append(out[i], plugincaps.StockBatch{BatchNumber: number, Quantity: take})
			taken[ref] += take
			need = money.Round(need-take, money.MaxDecimals)
			return nil
		}); err != nil {
			return nil, s.LogInfraError(ctx, "batch_pick.scan", err)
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
