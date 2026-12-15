package service

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
)

// countingFloorExecutor answers the minimum-price rule with a fixed floor and
// counts how often it is asked.
type countingFloorExecutor struct {
	calls atomic.Int64
	floor float64
}

func (e *countingFloorExecutor) Execute(_ context.Context, logicKey string, _ map[string]any, _ string) (*runner.Result, error) {
	if logicKey != minPriceGuardLogicKey {
		return nil, nil
	}
	e.calls.Add(1)
	return &runner.Result{Output: map[string]any{"min_price": e.floor}}, nil
}
func (e *countingFloorExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (e *countingFloorExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// A sale asks the rule about a line when it prices it and again when it
// checks the booked line. The same question in one request runs the rule
// once; a different price (a discounted line) is always asked afresh, and a
// request without the pricing cache remembers nothing.
func TestMinPriceFloor_RunsTheRuleOncePerExactInputInARequest(t *testing.T) {
	exec := &countingFloorExecutor{floor: 40}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	ctx := withPricingRequestCache(context.Background())
	for i := 0; i < 3; i++ {
		if got := minPriceFloor(ctx, "p1", 0, 50, 1); got != 40 {
			t.Fatalf("floor = %v, want 40", got)
		}
	}
	if n := exec.calls.Load(); n != 1 {
		t.Fatalf("rule ran %d times for one input, want 1", n)
	}

	// The booked price after a discount is another question.
	minPriceFloor(ctx, "p1", 0, 35, 1)
	// So is the product's own minimum, another product and another quantity.
	minPriceFloor(ctx, "p1", 45, 50, 1)
	minPriceFloor(ctx, "p2", 0, 50, 1)
	minPriceFloor(ctx, "p1", 0, 50, 2)
	if n := exec.calls.Load(); n != 5 {
		t.Fatalf("rule ran %d times for five distinct inputs, want 5", n)
	}

	// Another request starts clean, and a bare context is never remembered.
	minPriceFloor(withPricingRequestCache(context.Background()), "p1", 0, 50, 1)
	minPriceFloor(context.Background(), "p1", 0, 50, 1)
	minPriceFloor(context.Background(), "p1", 0, 50, 1)
	if n := exec.calls.Load(); n != 8 {
		t.Fatalf("rule ran %d times, want 8", n)
	}
}

// A price the pricing.resolve rule produced is raised to the product's own
// min_price, as the built-in engine raises it, unless the catalog price is
// itself under that minimum.
func TestApplyMinPriceGuard_UsesTheProductMinimum(t *testing.T) {
	ctx := context.Background()
	req := types.ResolvePriceRequest{ProductID: "p1", Quantity: 2}
	out := &types.ResolvePriceResponse{BasePrice: decimal.NewFromInt(100), FinalPrice: decimal.NewFromInt(80), Quantity: 2}
	applyMinPriceGuard(ctx, out, req, 90)
	if !out.FinalPrice.Equal(decimal.NewFromInt(90)) || !out.LineTotal.Equal(decimal.NewFromInt(180)) {
		t.Fatalf("guarded = %s / %s, want 90 / 180", out.FinalPrice, out.LineTotal)
	}
	cheap := &types.ResolvePriceResponse{BasePrice: decimal.NewFromInt(85), FinalPrice: decimal.NewFromInt(80), Quantity: 1}
	applyMinPriceGuard(ctx, cheap, req, 90)
	if !cheap.FinalPrice.Equal(decimal.NewFromInt(80)) {
		t.Fatalf("a product listed under its minimum was raised to %s", cheap.FinalPrice)
	}
}
