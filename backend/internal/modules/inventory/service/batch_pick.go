package service

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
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
