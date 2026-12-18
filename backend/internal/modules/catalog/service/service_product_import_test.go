package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type recordingInventoryPort struct {
	calls []plugincaps.StockUpdateRequest
}

func (r *recordingInventoryPort) AtomicStockUpdate(_ context.Context, req plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
	r.calls = append(r.calls, req)
	return plugincaps.StockUpdateResult{}, nil
}

func ptrFloat(v float64) *float64 { return &v }

func TestImportProducts_DryRunAndCommitUpsertWithAutoCategoriesAndStock(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product": {"id": "p-existing", "sku": "ESP-001", "name": "Old Espresso", "tenant_id": "t1", "company_id": "c1"},
		},
		createdRows:     map[string][]map[string]any{},
		updatedRowsByID: map[string]map[string]any{},
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p-existing", "sku": "ESP-001", "name": "Old Espresso", "tenant_id": "t1", "company_id": "c1"},
			},
			"Category": {
				{"id": "cat-drinks", "name": "Drinks", "tenant_id": "t1", "company_id": "c1"},
			},
			"Warehouse": {
				{"id": "wh-downtown", "name": "Downtown", "tenant_id": "t1", "company_id": "c1"},
				{"id": "wh-mall", "name": "Mall", "tenant_id": "t1", "company_id": "c1"},
			},
		},
	}
	inv := &recordingInventoryPort{}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, allowAll{})
	reg.Register(plugincaps.CapInventoryStock, inv)

	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     repo,
		Registry: reg,
		EventBus: events.NewBus(),
		TxMgr:    &stubTxManager{},
	}))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	req := types.ImportProductsRequest{
		CompanyID:          "c1",
		Mode:               "upsert",
		DryRun:             true,
		DefaultWarehouseID: "wh-downtown",
		Products: []types.ProductImportItem{
			{
				SKU:          "ESP-001",
				Name:         "Double Espresso",
				CategoryName: "Drinks",
				Price:        ptrFloat(4.5),
				CostPrice:    ptrFloat(1.2),
				InitialStock: ptrFloat(10),
			},
			{
				SKU:             "CRO-002",
				Name:            "Butter Croissant",
				CategoryName:    "Bakery",
				Barcode:         "6223000999001",
				Price:           ptrFloat(3.75),
				CostPrice:       ptrFloat(1.1),
				StockByLocation: map[string]float64{"Downtown": 25, "Mall": 15},
			},
			{
				SKU:   "BAD-PRICE",
				Name:  "Broken Item",
				Price: ptrFloat(-5),
			},
			{
				SKU:  "CRO-002",
				Name: "Duplicate Croissant",
			},
		},
	}

	// Dry run validates without writing products, categories, or stock.
	dryRes, err := svc.ImportProducts(ctx, req)
	if err != nil {
		t.Fatalf("dry run ImportProducts: %v", err)
	}
	if !dryRes.DryRun || dryRes.Total != 4 || dryRes.Updated != 1 || dryRes.Created != 1 || dryRes.Failed != 2 {
		t.Fatalf("unexpected dry run counts: %+v", dryRes)
	}
	if len(dryRes.CategoriesCreated) != 1 || dryRes.CategoriesCreated[0] != "Bakery" {
		t.Fatalf("expected planned category Bakery, got %+v", dryRes.CategoriesCreated)
	}
	if len(inv.calls) != 0 || len(repo.createdRows["Product"]) != 0 || len(repo.createdRows["Category"]) != 0 {
		t.Fatalf("dry run must not persist writes; inv=%d products=%d cats=%d",
			len(inv.calls), len(repo.createdRows["Product"]), len(repo.createdRows["Category"]))
	}

	// Commit persists updates, creates new categories & products, and seeds stock per warehouse.
	req.DryRun = false
	commitRes, err := svc.ImportProducts(ctx, req)
	if err != nil {
		t.Fatalf("commit ImportProducts: %v", err)
	}
	if commitRes.DryRun || commitRes.Updated != 1 || commitRes.Created != 1 || commitRes.Failed != 2 {
		t.Fatalf("unexpected commit counts: %+v", commitRes)
	}
	if commitRes.StockLinesPosted != 3 {
		t.Fatalf("expected 3 stock lines posted (1 default + 2 locations), got %d", commitRes.StockLinesPosted)
	}
	if len(repo.createdRows["Category"]) != 1 {
		t.Fatalf("expected 1 auto-created category, got %d", len(repo.createdRows["Category"]))
	}
	if len(repo.createdRows["Product"]) != 1 {
		t.Fatalf("expected 1 created product, got %d", len(repo.createdRows["Product"]))
	}
	if _, updated := repo.updatedRowsByID["p-existing"]; !updated {
		t.Fatalf("expected existing product p-existing to be updated")
	}
	if len(inv.calls) != 2 {
		t.Fatalf("expected 2 AtomicStockUpdate batches, got %d", len(inv.calls))
	}
	if len(inv.calls[1].Items) != 2 {
		t.Fatalf("expected 2 warehouse stock lines for Butter Croissant, got %+v", inv.calls[1].Items)
	}
}

func TestImportProducts_CreateOnlySkipsExistingSKUs(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		get: map[string]map[string]any{
			"Product": {"id": "p-existing", "sku": "ESP-001", "name": "Old Espresso", "tenant_id": "t1", "company_id": "c1"},
		},
		createdRows:     map[string][]map[string]any{},
		updatedRowsByID: map[string]map[string]any{},
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p-1", "sku": "SKU-1", "name": "Existing", "tenant_id": "t1", "company_id": "c1"},
			},
		},
	}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, allowAll{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD:     repo,
		Registry: reg,
		EventBus: events.NewBus(),
		TxMgr:    &stubTxManager{},
	}))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	res, err := svc.ImportProducts(ctx, types.ImportProductsRequest{
		CompanyID: "c1",
		Mode:      "create_only",
		Products: []types.ProductImportItem{
			{SKU: "SKU-1", Name: "Should Skip", Price: ptrFloat(10)},
			{SKU: "SKU-2", Name: "New Product", Price: ptrFloat(12)},
		},
	})
	if err != nil {
		t.Fatalf("ImportProducts create_only: %v", err)
	}
	if res.Skipped != 1 || res.Created != 1 || res.Updated != 0 {
		t.Fatalf("expected skipped=1 created=1 updated=0, got %+v", res)
	}
	if res.Rows[0].Action != "skip" || res.Rows[1].Action != "create" {
		t.Fatalf("unexpected row actions: %+v", res.Rows)
	}
}
