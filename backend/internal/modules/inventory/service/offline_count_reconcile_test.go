package service

import (
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func TestIsLateOfflineMovement(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	earlier := now.Add(-1 * time.Hour)
	for _, tc := range []struct {
		name     string
		moveType string
		happened time.Time
		want     bool
	}{
		{"late offline sale", "sale", earlier, true},
		{"late offline return restock", "return_restock", earlier, true},
		{"online sale without happened_at", "sale", time.Time{}, false},
		{"sale at moved_at", "sale", now, false},
		{"sale after moved_at", "sale", now.Add(time.Minute), false},
		{"adjustment ignored", "adjustment", earlier, false},
		{"goods receipt ignored", "goods_receipt", earlier, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := isLateOfflineMovement(stockMutationCommand{MovementType: tc.moveType}, tc.happened, now)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildCountReconcileMovementOffsetsSignAndCost(t *testing.T) {
	scope := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}
	match := &approvedCountMatch{countID: "cnt-1", countNumber: "SC-001"}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	t.Run("offline sale creates positive adjustment", func(t *testing.T) {
		cmd := stockMutationCommand{
			ProductID: "p1", WarehouseID: "w1", MovementType: "sale", Delta: -3, ReferenceID: "sale-1",
		}
		orig := types.StockMovement{BaseModel: types.BaseModel{ID: "mov-1"}, UnitCost: 12.5, ProductName: "Tea", WarehouseName: "Main"}
		adj, pending := buildCountReconcileMovement(scope, match, cmd, orig, now)
		if adj.MovementType != "adjustment" || adj.Quantity != 3 || adj.TotalValue != 37.5 {
			t.Fatalf("unexpected adjustment: %+v", adj)
		}
		if adj.ReferenceType != stockCountReconcileReference || adj.ReferenceID != "cnt-1:sale-1" {
			t.Fatalf("unexpected reference: %s/%s", adj.ReferenceType, adj.ReferenceID)
		}
		if pending.line.QuantityChange != 3 || pending.line.UnitCost != 12.5 {
			t.Fatalf("unexpected pending line: %+v", pending.line)
		}
	})

	t.Run("offline return restock creates negative adjustment", func(t *testing.T) {
		cmd := stockMutationCommand{
			ProductID: "p1", WarehouseID: "w1", MovementType: "return_restock", Delta: 2, ReferenceID: "ret-1",
		}
		orig := types.StockMovement{BaseModel: types.BaseModel{ID: "mov-2"}, UnitCost: 8}
		adj, pending := buildCountReconcileMovement(scope, match, cmd, orig, now)
		if adj.Quantity != -2 || adj.TotalValue != -16 || pending.line.QuantityChange != -2 {
			t.Fatalf("unexpected return reconcile: adj=%+v pending=%+v", adj, pending)
		}
	})
}
