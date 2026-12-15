package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

var errInsufficientStock = errors.New("insufficient stock")

type lastUnitInventory struct {
	mu      sync.Mutex
	onHand  float64
	success atomic.Int32
}

func (s *lastUnitInventory) AtomicStockUpdate(_ context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, item := range req.Items {
		if item.Delta >= 0 {
			continue
		}
		if s.onHand+item.Delta < 0 {
			return plugincaps.StockUpdateResult{}, errInsufficientStock
		}
		s.onHand += item.Delta
		s.success.Add(1)
	}
	return plugincaps.StockUpdateResult{}, nil
}

func TestBWC535_ConcurrentSalesLastUnit(t *testing.T) {
	inv := &lastUnitInventory{onHand: 1}
	const workers = 8
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			_, _ = inv.AtomicStockUpdate(context.Background(), plugincaps.StockUpdateRequest{
				Items: []plugincaps.StockItem{{ProductID: "p1", WarehouseID: "w1", Delta: -1}},
			})
		}()
	}
	wg.Wait()

	if got := inv.success.Load(); got != 1 {
		t.Fatalf("successful sales=%d want exactly 1 for last unit", got)
	}
	if inv.onHand != 0 {
		t.Fatalf("onHand=%v want 0", inv.onHand)
	}
}
