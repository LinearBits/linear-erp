//go:build integration

package http_test

import (
	"maps"
	"testing"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	inventory "github.com/LinearBits/linear-erp/internal/modules/inventory/service"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestOpeningStockReconcilesWeightedCostRounding(t *testing.T) {
	f, done := newInventoryFlow(t)
	defer done()
	second := uuid.NewString()
	if _, err := f.db.Exec(f.ctx, `INSERT INTO warehouses (id,tenant_id,company_id,name) VALUES ($1,$2,$3,'Rounding warehouse')`, second, f.tenantID, f.companyID); err != nil {
		t.Fatal(err)
	}
	report := inventory.NewInventoryValuationEngine(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(f.db))})
	ctx := tenant.WithScope(f.ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, Role: "tenant_admin", UserID: "it-inv-user"})
	for _, tc := range []struct {
		name                       string
		paidQty, freeQty, rounding float64
	}{
		{"rounded upward", 10000, 10001, 0.5},
		{"rounded downward", 10001, 10000, -0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			product := uuid.NewString()
			if _, err := f.db.Exec(f.ctx, `INSERT INTO products (id,tenant_id,company_id,name,track_inventory,cost_price) VALUES ($1,$2,$3,'Valuation rounding item',true,0)`, product, f.tenantID, f.companyID); err != nil {
				t.Fatal(err)
			}
			open := func(warehouse string, qty, rate float64) map[string]float64 {
				id := uuid.NewString()
				f.mustCall("adjustStock", map[string]any{"id": id, "product_id": product, "warehouse_id": warehouse, "adjustment_type": "opening", "quantity": qty, "unit_cost": rate})
				return saleJournalNet(ctx, t, f.db, f.tenantID, f.companyID, "stock-adjustment:"+id)
			}
			equity := open(testutil.InventoryWarehouseID, tc.paidQty, 1)
			if !maps.Equal(equity, map[string]float64{"1200": tc.paidQty, "3900": -tc.paidQty}) {
				t.Fatalf("historical opening entry = %v", equity)
			}
			free := open(second, tc.freeQty, 0)
			if !maps.Equal(free, map[string]float64{"1200": tc.rounding, "5200": -tc.rounding}) {
				t.Fatalf("free opening valuation entry = %v, want inventory %v and opposite inventory adjustment", free, tc.rounding)
			}
			res, err := report.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{ProductID: product})
			if err != nil || len(res.Items) != 1 || res.Items[0].UnitCost != 0.5 || res.TotalValuation != 10000.50 || equity["1200"]+free["1200"] != res.TotalValuation {
				t.Fatalf("valuation = %+v, error %v", res, err)
			}
		})
	}
}
