package service

import (
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// One shirt rung up at 100 (with modifiers) and one at 10.
func twoPriceSale(repo *testutil.MockEntityRepository) {
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0, "line_total": 100.0},
			map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0},
		},
	})
}

func TestValidateReturn_UnnamedLineRefundsTheCheapestUnit(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	twoPriceSale(repo)
	out := validateOne(t, testReturnEngine(repo), adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if !out.Valid || out.TotalRefund != 10 || len(out.Items) != 1 {
		t.Fatalf("refund = %+v, want the 10 line", out)
	}
	if takes := out.Items[0].SaleLines; len(takes) != 1 || takes[0].Index != 1 || takes[0].Quantity != 1 {
		t.Fatalf("sale lines = %+v, want line 1", takes)
	}
}

func TestValidateReturn_NamedLineRefundsThatLine(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	twoPriceSale(repo)
	first := 0
	out := validateOne(t, testReturnEngine(repo), adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1, SaleLineIndex: &first}},
	})
	if !out.Valid || out.TotalRefund != 100 {
		t.Fatalf("refund = %+v, want the 100 line", out)
	}
	wrong := 5
	out = validateOne(t, testReturnEngine(repo), adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1, SaleLineIndex: &wrong}},
	})
	if out.Valid {
		t.Fatalf("a line the sale does not have was accepted: %+v", out)
	}
}

// A return that recorded its line spent that line; an older one, without the
// record, was taken from the first matching line, as allocation then did.
func TestValidateReturn_PriorReturnsSpendTheLinesTheyTook(t *testing.T) {
	for _, tc := range []struct {
		name  string
		prior map[string]any
		want  float64
	}{
		{"recorded cheap line", map[string]any{"product_id": "p1", "quantity_returned": 1.0,
			"sale_lines": []any{map[string]any{"index": 1, "quantity": 1.0}}}, 100},
		{"recorded dear line", map[string]any{"product_id": "p1", "quantity_returned": 1.0,
			"sale_lines": []any{map[string]any{"index": 0, "quantity": 1.0}}}, 10},
		{"legacy return took the first line", map[string]any{"product_id": "p1", "quantity_returned": 1.0}, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			twoPriceSale(repo)
			repo.Seed("Return", map[string]any{
				"id": "r1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "Completed",
				"items": []any{tc.prior},
			})
			out := validateOne(t, testReturnEngine(repo), adminReturnCtx(), plugincaps.ValidateReturnRequest{
				SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
			})
			if !out.Valid || out.TotalRefund != tc.want {
				t.Fatalf("refund = %+v, want %v", out, tc.want)
			}
		})
	}
}

func TestValidateReturn_PriorReturnWithForeignLineIsRefused(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	twoPriceSale(repo)
	repo.Seed("Return", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "Completed",
		"items": []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0,
			"sale_lines": []any{map[string]any{"index": 7, "quantity": 1.0}}}},
	})
	out, err := testReturnEngine(repo).ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if err == nil || !strings.Contains(err.Error(), "prior return items do not match the sale") {
		t.Fatalf("a prior return naming a line the sale lacks: out=%+v err=%v", out, err)
	}
}
