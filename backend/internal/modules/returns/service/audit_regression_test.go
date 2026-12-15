package service

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestTinyReturnMustMatchAndConsumeActualSaleQuantity(t *testing.T) {
	lines := []returnOpenLine{{ProductID: "p1", Qty: 1, Remaining: 1, Net: 10}}
	if items, issues := allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "unknown", Quantity: 1e-7}}, lines, 0, 2); len(items) != 0 || len(issues) == 0 {
		t.Fatalf("nonexistent tiny return accepted: %v, %v", items, issues)
	}
	items, issues := allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1e-7}}, lines, 0, 2)
	if len(items) != 1 || len(issues) != 0 || items[0].Quantity != 1e-7 {
		t.Fatalf("real tiny return rejected: %v, %v", items, issues)
	}
	items, issues = allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1 + 1e-7}}, lines, 0, 2)
	if len(items) != 1 || len(issues) != 0 || items[0].Quantity != 1 {
		t.Fatalf("excess tolerance quantity returned to inventory: %v, %v", items, issues)
	}
}

func TestReturnIdentifiersNormalizeAcrossLookupAndAllocation(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "variant_id": "v1", "quantity": 1.0, "line_total": 10.0}},
	})
	out, err := testReturnEngine(repo).ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: " s1 ", Items: []plugincaps.ReturnItemItem{{ProductID: " p1 ", VariantID: " v1 ", Quantity: 1}},
	})
	if err != nil || !out.Valid || out.NetRefund != 10 {
		t.Fatalf("valid return identifiers refused: %v, %v", out, err)
	}
}

type errorSalesLookup struct {
	plugincaps.SalesLookupPort
	err error
}

func (p errorSalesLookup) GetSale(context.Context, string, string, string) (map[string]any, error) {
	return nil, p.err
}

func TestReturnValidationPropagatesLookupErrorAndRejectsInvalidFee(t *testing.T) {
	failure := errors.New("storage unavailable")
	e := NewReturnEngine(nil, errorSalesLookup{err: failure}, nil)
	req := plugincaps.ValidateReturnRequest{SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}}
	if _, err := e.ValidateReturn(adminReturnCtx(), req); !errors.Is(err, failure) {
		t.Fatalf("lookup error obscured: %v", err)
	}
	for _, fee := range []float64{-1, 101, math.NaN(), math.Inf(1)} {
		req.RestockingFeePercent = fee
		if _, err := e.ValidateReturn(adminReturnCtx(), req); err == nil || errors.Is(err, failure) {
			t.Errorf("invalid fee %v not rejected before lookup: %v", fee, err)
		}
	}
}
