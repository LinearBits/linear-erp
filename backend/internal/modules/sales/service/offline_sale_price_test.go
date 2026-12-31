package service

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

type priceHistoryCRUD struct {
	plugincaps.CRUDPort
	rows       []map[string]any
	reads      int
	lastFilter map[string]any
}

func (c *priceHistoryCRUD) List(_ context.Context, entity string, filter map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity != "PriceHistory" {
		return nil, 0, nil
	}
	c.reads++
	c.lastFilter = filter
	start := int(offset)
	if start >= len(c.rows) {
		return nil, int64(len(c.rows)), nil
	}
	end := len(c.rows)
	if limit > 0 && start+int(limit) < end {
		end = start + int(limit)
	}
	return c.rows[start:end], int64(len(c.rows)), nil
}

func TestQueuedPricesBooksAnOfflineSaleAtAPriceTheCatalogListed(t *testing.T) {
	queuedAt := time.Now().Add(-time.Hour)
	history := []map[string]any{
		{"product_id": "tea", "old_price": 57.0, "new_price": 60.0},
		{"product_id": "coffee", "variant_id": "dark", "old_price": 110.0, "new_price": 120.0},
	}
	tea, coffee := &types.Product{Price: 60}, &types.Product{Price: 90}
	dark := &types.ProductVariant{Price: 120}
	for name, tc := range map[string]struct {
		queued            *time.Time
		item              types.ProcessSaleItem
		product           *types.Product
		variant           *types.ProductVariant
		server, modifiers float64
		want              float64
	}{
		"the price before the change":                {&queuedAt, types.ProcessSaleItem{ProductID: "tea", UnitPrice: decimal.NewFromInt(57)}, tea, nil, 60, 0, 57},
		"with its modifiers":                         {&queuedAt, types.ProcessSaleItem{ProductID: "tea", UnitPrice: decimal.NewFromInt(62)}, tea, nil, 65, 5, 62},
		"a variant's own earlier price":              {&queuedAt, types.ProcessSaleItem{ProductID: "coffee", VariantID: "dark", UnitPrice: decimal.NewFromInt(110)}, coffee, dark, 120, 0, 110},
		"the shelf price when a price list is lower": {&queuedAt, types.ProcessSaleItem{ProductID: "tea", UnitPrice: decimal.NewFromInt(60)}, tea, nil, 50, 0, 60},
		"a price nobody set":                         {&queuedAt, types.ProcessSaleItem{ProductID: "tea", UnitPrice: decimal.NewFromInt(1)}, tea, nil, 60, 0, 60},
		"another variant's price":                    {&queuedAt, types.ProcessSaleItem{ProductID: "coffee", UnitPrice: decimal.NewFromInt(110)}, coffee, nil, 90, 0, 90},
		"a sale rung up online":                      {nil, types.ProcessSaleItem{ProductID: "tea", UnitPrice: decimal.NewFromInt(57)}, tea, nil, 60, 0, 60},
	} {
		t.Run(name, func(t *testing.T) {
			q := &queuedPrices{repo: &priceHistoryCRUD{rows: history}, p: saleParams{QueuedAt: tc.queued}}
			got, err := q.price(context.Background(), tc.item, tc.product, tc.variant, tc.server, tc.modifiers, 2)
			if err != nil || got != tc.want {
				t.Fatalf("price = %v, %v; want %v", got, err, tc.want)
			}
			if kept := len(q.kept) == 1; kept != (tc.want != tc.server) {
				t.Fatalf("kept = %v; the audit must list exactly the lines not at the server's price", q.kept)
			}
		})
	}
}

func TestQueuedPricesReadsTheHistoryOnce(t *testing.T) {
	queuedAt := time.Now()
	repo := &priceHistoryCRUD{}
	q := &queuedPrices{repo: repo, p: saleParams{QueuedAt: &queuedAt}}
	for range 3 {
		if _, err := q.price(context.Background(), types.ProcessSaleItem{ProductID: "tea", UnitPrice: decimal.NewFromInt(1)}, &types.Product{Price: 60}, nil, 60, 0, 2); err != nil {
			t.Fatal(err)
		}
	}
	if repo.reads != 1 {
		t.Fatalf("read the price history %d times, want once", repo.reads)
	}
}

func TestQueuedPricesSetsUpperBoundAndPaginatesPast500(t *testing.T) {
	queuedAt := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	rows := make([]map[string]any, 501)
	for i := range 500 {
		rows[i] = map[string]any{"product_id": "other", "old_price": 1.0, "new_price": 2.0}
	}
	rows[500] = map[string]any{"product_id": "tea", "old_price": 45.0, "new_price": 60.0}
	repo := &priceHistoryCRUD{rows: rows}
	q := &queuedPrices{repo: repo, p: saleParams{QueuedAt: &queuedAt}}
	got, err := q.price(context.Background(), types.ProcessSaleItem{ProductID: "tea", UnitPrice: decimal.NewFromInt(45)}, &types.Product{Price: 60}, nil, 60, 0, 2)
	if err != nil || got != 45 {
		t.Fatalf("price = %v, %v; want 45 from page 2", got, err)
	}
	if repo.reads != 2 {
		t.Fatalf("reads = %d, want 2 pages", repo.reads)
	}
	eff, _ := repo.lastFilter["effective_at"].(map[string]any)
	if eff["$lte"] != queuedAt.UTC().Format(time.RFC3339) {
		t.Fatalf("effective_at filter = %+v, want $lte=%s", eff, queuedAt.UTC().Format(time.RFC3339))
	}
}
