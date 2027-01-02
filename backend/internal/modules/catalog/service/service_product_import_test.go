package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type recordingInventoryPort struct {
	opened []plugincaps.OpeningStockRequest
}

func (r *recordingInventoryPort) PostOpeningStock(_ context.Context, req plugincaps.OpeningStockRequest) (plugincaps.OpeningStockResult, error) {
	r.opened = append(r.opened, req)
	return plugincaps.OpeningStockResult{}, nil
}

func (r *recordingInventoryPort) AtomicStockUpdate(context.Context, plugincaps.StockUpdateRequest) (plugincaps.StockUpdateResult, error) {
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
	if len(inv.opened) != 0 || len(repo.createdRows["Product"]) != 0 || len(repo.createdRows["Category"]) != 0 {
		t.Fatalf("dry run must not persist writes; inv=%d products=%d cats=%d",
			len(inv.opened), len(repo.createdRows["Product"]), len(repo.createdRows["Category"]))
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
	if len(inv.opened) != 3 {
		t.Fatalf("expected 3 opening stock adjustments, got %+v", inv.opened)
	}
	first := inv.opened[0]
	if first.ProductID != "p-existing" || first.WarehouseID != "wh-downtown" || first.Quantity != 10 || first.UnitCost == nil || *first.UnitCost != 1.2 {
		t.Fatalf("opening stock = %+v", first)
	}

	// The same file again: the product's stock has moved, so nothing is added.
	repo.list["StockMovement"] = []map[string]any{
		{"id": "mv-1", "product_id": "p-existing", "warehouse_id": "wh-downtown", "tenant_id": "t1", "company_id": "c1"},
	}
	req.Products = req.Products[:1]
	for _, dry := range []bool{true, false} {
		req.DryRun = dry
		again, err := svc.ImportProducts(ctx, req)
		if err != nil {
			t.Fatalf("repeated import: %v", err)
		}
		if again.Updated != 1 || again.Failed != 0 || again.StockLinesPosted != 0 || again.Rows[0].StockSeeded != 0 || again.Rows[0].Note == "" {
			t.Fatalf("repeated import (dry=%v) = %+v", dry, again)
		}
	}
	// Opening stock still waiting for approval has not moved, but is not asked for twice.
	repo.list["StockMovement"] = nil
	repo.list["StockAdjustment"] = []map[string]any{
		{"id": "adj-1", "product_id": "p-existing", "warehouse_id": "wh-downtown", "status": "pending_approval", "tenant_id": "t1", "company_id": "c1"},
	}
	if _, err := svc.ImportProducts(ctx, req); err != nil {
		t.Fatalf("import while approval waits: %v", err)
	}
	if len(inv.opened) != 3 {
		t.Fatalf("repeated import added opening stock: %+v", inv.opened)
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

func TestImportProducts_TakesTheTaxCategoryAndRate(t *testing.T) {
	repo := &stubCatalogEntityRepo{createdRows: map[string][]map[string]any{}}
	res, err := newFixesTestService(repo, nil).ImportProducts(fixesTestCtx(), types.ImportProductsRequest{
		CompanyID: "c1",
		Products: []types.ProductImportItem{
			{SKU: "BREAD", Name: "Bread", TaxCategory: " Food "},
			{SKU: "BOOK", Name: "Book", TaxRate: ptrFloat(0)},
			{SKU: "WINE", Name: "Wine", TaxRate: ptrFloat(500)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 2 || res.Rows[2].Error != "tax_rate must be from 0 to 100" {
		t.Fatalf("import = %+v", res)
	}
	bread, book := repo.createdRows["Product"][0], repo.createdRows["Product"][1]
	if _, set := bread["tax_rate"]; bread["tax_category"] != "Food" || set {
		t.Errorf("bread was saved with %v", bread)
	}
	if _, set := book["tax_category"]; book["tax_rate"] != 0.0 || set {
		t.Errorf("a book taxed at 0 percent was saved with %v", book)
	}
}

// The preview says which rows the import will refuse for their name, so the
// file can be corrected before anything is saved.
func TestImportPreviewRefusesANameAlreadyTaken(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p1", "sku": "MUG-1", "name": "Blue Mug", "tenant_id": "t1", "company_id": "c1"},
			},
		},
	}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, allowAll{})
	reg.Register(plugincaps.CapInventoryStock, &recordingInventoryPort{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: repo, Registry: reg, EventBus: events.NewBus(), TxMgr: &stubTxManager{},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})

	res, err := svc.ImportProducts(ctx, types.ImportProductsRequest{
		CompanyID: "c1", Mode: "upsert", DryRun: true,
		Products: []types.ProductImportItem{
			{SKU: "MUG-1", Name: "Blue Mug"},
			{SKU: "MUG-2", Name: " blue mug "},
			{SKU: "CUP-1", Name: "Cup"},
			{SKU: "CUP-2", Name: "Cup"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"update", "error", "create", "error"}
	for i, row := range res.Rows {
		if row.Action != want[i] {
			t.Errorf("row %d: action %q (%s), want %q", row.Row, row.Action, row.Error, want[i])
		}
	}
	if res.Created != 1 || res.Updated != 1 || res.Failed != 2 {
		t.Errorf("counts = %+v", res)
	}
}

func TestImportProducts_ArchivedSKUAndFailedOpeningStockAccounting(t *testing.T) {
	repo := &stubCatalogEntityRepo{
		createdRows: map[string][]map[string]any{},
		list: map[string][]map[string]any{
			"Product": {
				{"id": "p-arch", "sku": "ARCH-1", "name": "Old Arch", "archived": true, "tenant_id": "t1", "company_id": "c1"},
			},
			"Warehouse": {
				{"id": "wh-1", "name": "Main", "tenant_id": "t1", "company_id": "c1"},
			},
		},
	}
	failingStock := &struct{ recordingInventoryPort }{}
	_ = failingStock
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, allowAll{})
	reg.Register(plugincaps.CapInventoryStock, &failingOpeningStockPort{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: repo, Registry: reg, EventBus: events.NewBus(), TxMgr: &stubTxManager{},
	}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})

	dry, err := svc.ImportProducts(ctx, types.ImportProductsRequest{
		CompanyID: "c1", DryRun: true,
		Products: []types.ProductImportItem{
			{SKU: "ARCH-1", Name: "Old Arch"},
			{SKU: "NEW-1", Name: "Cup", Barcode: "BC-DUP"},
			{SKU: "NEW-2", Name: "Saucer", Barcode: "BC-DUP"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if dry.Failed != 2 || dry.Created != 1 {
		t.Fatalf("dry archived/barcode counts = %+v", dry)
	}

	commit, err := svc.ImportProducts(ctx, types.ImportProductsRequest{
		CompanyID: "c1", DefaultWarehouseID: "wh-1",
		Products: []types.ProductImportItem{
			{SKU: "NEW-3", Name: "Plate", InitialStock: ptrFloat(5)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if commit.Created+commit.Updated+commit.Skipped+commit.Failed != commit.Total || commit.Failed != 1 {
		t.Fatalf("stock error double-counted summary: %+v", commit)
	}
}

type failingOpeningStockPort struct{ recordingInventoryPort }

func (*failingOpeningStockPort) PostOpeningStock(context.Context, plugincaps.OpeningStockRequest) (plugincaps.OpeningStockResult, error) {
	return plugincaps.OpeningStockResult{}, apperr.Conflict("stock locked")
}
