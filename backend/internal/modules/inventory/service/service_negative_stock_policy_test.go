package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

type failingSystemSettingPort struct {
	plugincaps.CRUDPort
}

func (p failingSystemSettingPort) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "SystemSetting" {
		return nil, 0, errors.New("settings unavailable")
	}
	return p.CRUDPort.List(ctx, entity, filters, limit, offset)
}

// TestAtomicStockUpdate_EnforcesNegativeStockPolicy: the company's "Sell
// below zero stock" switch (on unless saved off) is the ceiling, and a
// product with allow_negative_stock off opts out of it.
func TestAtomicStockUpdate_EnforcesNegativeStockPolicy(t *testing.T) {
	tests := []struct {
		name       string
		onHand     float64
		available  float64
		allowNeg   bool
		companyOff bool
		companyOn  bool
		quantity   float64
		wantErr    bool
		errSubstr  string
	}{
		{
			name: "allows deduction within stock", onHand: 10, available: 10, allowNeg: false,
			quantity: -5, wantErr: false,
		},
		{
			name: "rejects oversell of a product that opted out", onHand: 2, available: 2, allowNeg: false,
			quantity: -5, wantErr: true, errSubstr: "stock cannot go negative",
		},
		{
			name: "a product that opted out stays at zero even when the company sells short", onHand: 2, available: 2,
			allowNeg: false, companyOn: true, quantity: -5, wantErr: true, errSubstr: "stock cannot go negative",
		},
		{
			name: "allows a short sale by default", onHand: 2, available: 2, allowNeg: true,
			quantity: -5, wantErr: false,
		},
		{
			name: "rejects a short sale when the company turns it off", onHand: 2, available: 2, allowNeg: true,
			companyOff: true, quantity: -5, wantErr: true, errSubstr: "does not sell below zero stock",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			mock := testutil.NewMockEntityRepository()
			seedProduct(mock, "p1", tt.allowNeg)
			if tt.companyOn || tt.companyOff {
				mock.Seed("SystemSetting", map[string]any{
					"id": "inv-neg", "tenant_id": "t1", "company_id": "c1",
					"category": "inventory", "setting_key": "negative_stock", "setting_value": tt.companyOn,
				})
			}
			mock.Seed("Warehouse", map[string]any{
				"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main",
			})
			mock.Seed("StockLevel", map[string]any{
				"id": "sl-1", "tenant_id": "t1", "company_id": "c1",
				"product_id": "p1", "warehouse_id": "w1",
				"quantity_on_hand": tt.onHand, "quantity_available": tt.available,
			})
			svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))

			// What the till asks before payment agrees with the sale, also when the
			// cart carries the item on two lines.
			for _, lines := range [][]types.StockUpdateItem{
				{{ProductID: "p1", WarehouseID: "w1", QuantityChange: tt.quantity}},
				{{ProductID: "p1", WarehouseID: "w1", QuantityChange: tt.quantity + 1}, {ProductID: "p1", WarehouseID: "w1", QuantityChange: -1}},
			} {
				asked := svc.CheckSaleStock(ctx, types.AtomicStockUpdateRequest{Items: lines, MovementType: "sale"})
				if (asked != nil) != tt.wantErr || (asked != nil && !strings.Contains(asked.Error(), tt.errSubstr)) {
					t.Fatalf("CheckSaleStock(%d lines) = %v, want refusal %t", len(lines), asked, tt.wantErr)
				}
			}

			_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
				Items:        []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w1", QuantityChange: tt.quantity}},
				MovementType: "sale",
				Reason:       "negative stock policy test",
				ReferenceID:  "sale-neg-1",
			})
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error for negative stock policy violation")
				}
				if tt.errSubstr != "" && !strings.Contains(err.Error(), tt.errSubstr) {
					t.Fatalf("error=%q want substring %q", err.Error(), tt.errSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestAtomicStockUpdate_RejectsOversellWhenCompanyPolicyIsUnavailable(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedProduct(mock, "p1", true)
	mock.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	mock.Seed("StockLevel", map[string]any{
		"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 2.0, "quantity_available": 2.0,
	})
	port := failingSystemSettingPort{CRUDPort: crud.NewCRUDPort(mock)}
	svc := NewService(inventoryTestDepsWith(port, events.NewBus(), &stubInventoryTxManager{}))

	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		Items:        []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w1", QuantityChange: -5}},
		MovementType: "sale",
		ReferenceID:  "sale-settings-error",
	})
	if err == nil || !strings.Contains(err.Error(), "settings unavailable") {
		t.Fatalf("oversell with unavailable policy: got %v, want settings error", err)
	}
	level := mockStockLevel(t, mock, "sl-1")
	if level.QuantityOnHand != 2 || level.QuantityAvailable != 2 {
		t.Fatalf("stock changed after policy error: %+v", level)
	}
	movements, _, err := mock.List(ctx, "StockMovement", map[string]any{"reference_id": "sale-settings-error"}, 10, 0)
	if err != nil || len(movements) != 0 {
		t.Fatalf("movements after policy error: %v, %v", movements, err)
	}
}
