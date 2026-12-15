package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

func TestBWC502_StockNeverNegative(t *testing.T) {
	cases := []struct {
		name     string
		onHand   float64
		qty      float64
		allowNeg bool
		wantErr  bool
	}{
		{name: "deduction within stock", onHand: 10, qty: -4, allowNeg: false, wantErr: false},
		{name: "oversell rejected", onHand: 1, qty: -2, allowNeg: false, wantErr: true},
		{name: "negative allowed when configured", onHand: 1, qty: -2, allowNeg: true, wantErr: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			mock := testutil.NewMockEntityRepository()
			seedProduct(mock, "p1", tc.allowNeg)
			mock.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1"})
			mock.Seed("StockLevel", map[string]any{
				"id": "sl-1", "tenant_id": "t1", "company_id": "c1",
				"product_id": "p1", "warehouse_id": "w1",
				"quantity_on_hand": tc.onHand, "quantity_available": tc.onHand,
			})
			svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))

			_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
				Items:        []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w1", QuantityChange: tc.qty}},
				MovementType: "sale",
				ReferenceID:  "sale-bwc-1",
			})
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "stock cannot go negative") {
					t.Fatalf("expected negative-stock rejection, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
