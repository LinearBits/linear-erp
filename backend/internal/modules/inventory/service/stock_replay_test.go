package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type companyScopedInventorySnapshot struct {
	plugincaps.CatalogProductSnapshotPort
}

func (s companyScopedInventorySnapshot) GetSnapshots(ctx context.Context, productIDs, variantIDs []string) (plugincaps.CatalogSnapshots, error) {
	return snapshotsOneByOne(ctx, s, productIDs, variantIDs)
}

func (s companyScopedInventorySnapshot) GetProductSnapshot(ctx context.Context, id string) (*plugincaps.ProductSnapshot, error) {
	scope := tenant.FromContext(ctx)
	if scope.TenantID != "t1" || scope.CompanyID != "c1" {
		return nil, errors.New("product snapshot lacks resolved company scope")
	}
	return s.CatalogProductSnapshotPort.GetProductSnapshot(ctx, id)
}

func TestAtomicStockUpdateAdoptsCompanyScope(t *testing.T) {
	svc, repo, scopedCtx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	svc.(*DefaultService).catalogSnap = companyScopedInventorySnapshot{svc.(*DefaultService).catalogSnap}
	if _, err := repo.Update(scopedCtx, "Product", "p1", map[string]any{"cost_price": 4.0}); err != nil {
		t.Fatal(err)
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1"})
	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		CompanyID: "c1", MovementType: "goods_receipt", ReferenceID: "adopt-company",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 2, UnitCost: 10}},
	})
	quantity := onHand(t, repo, "sl-src")
	if err != nil || quantity != 12 {
		t.Fatalf("company-scoped stock update err = %v, on hand = %v", err, quantity)
	}
	product, err := repo.Get(scopedCtx, "Product", "p1")
	if err != nil || product["cost_price"] != 5.0 {
		t.Fatalf("company-scoped cost update err = %v, product = %v", err, product)
	}
}

func TestAtomicStockUpdateRequiresTenantScope(t *testing.T) {
	svc, _, _ := transferTestService(t)
	svc.(*DefaultService).catalogSnap = companyScopedInventorySnapshot{svc.(*DefaultService).catalogSnap}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{CompanyID: "c1"})
	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		TenantID: "t1", CompanyID: "c1", MovementType: "adjustment", ReferenceID: "missing-tenant",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 1}},
	})
	if !apperr.IsForbidden(err) {
		t.Fatalf("missing tenant err = %v, want forbidden", err)
	}
}

func TestAtomicStockUpdateRejectsGoodsReceiptForUntrackedProduct(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"track_inventory": false}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: "untracked-receipt",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 1, UnitCost: 10}},
	})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("goods receipt for non-stock product = %v, want validation error", err)
	}
	if got := onHand(t, repo, "sl-src"); got != 10 {
		t.Fatalf("stock changed after rejected receipt: %v", got)
	}
	rows, _, err := repo.List(ctx, "StockMovement", nil, 10, 0)
	if err != nil || len(rows) != 0 {
		t.Fatalf("rejected receipt movements = %v, %v", rows, err)
	}
	out, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "sale", ReferenceID: "untracked-sale",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -1}},
	})
	if err != nil || len(out.UpdatedItems) != 0 {
		t.Fatalf("non-stock sale = %+v, %v; want no stock movement", out, err)
	}
}

func TestAtomicStockUpdateMeasuresRoundedReceiptValuation(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 10.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, "StockLevel", "sl-src", map[string]any{"quantity_on_hand": 1000.0, "quantity_available": 1000.0}); err != nil {
		t.Fatal(err)
	}
	req := types.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: "rounded-value-receipt", MeasureValuation: true,
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 1, UnitCost: 10.01}},
	}
	out, err := svc.AtomicStockUpdate(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if got := out.ValuationChanges["p1"]; got != 10 {
		t.Fatalf("valuation change = %v, want 10 despite purchase cost 10.01", got)
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); !apperr.IsConflict(err) {
		t.Fatalf("measured replay = %v, want conflict", err)
	}
}

func TestAtomicStockUpdateMeasuresRevaluationAcrossWarehouses(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 10.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Update(ctx, "StockLevel", "sl-src", map[string]any{"quantity_on_hand": 1000.0, "quantity_available": 1000.0}); err != nil {
		t.Fatal(err)
	}
	out, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: "cross-warehouse-receipt", MeasureValuation: true,
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-dst", QuantityChange: 1, UnitCost: 20}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.ValuationChanges["p1"]; got != 20.01 {
		t.Fatalf("valuation change across warehouses = %v, want 20.01", got)
	}
}

type retryCallbackTxManager struct {
	attempts int
}

func (m *retryCallbackTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	for i := 0; i < 2; i++ {
		m.attempts++
		if err := fn(ctx, nil); err != nil {
			return err
		}
	}
	return nil
}

func (m *retryCallbackTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return m.WithTx(ctx, fn)
}

func TestAtomicStockUpdate_RetryDoesNotDuplicateResponseItems(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	txMgr := &retryCallbackTxManager{}
	svc.(*DefaultService).txMgr = txMgr
	out, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "adjustment", ReferenceID: "adjustment-retry",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 2}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if txMgr.attempts != 2 || len(out.UpdatedItems) != 1 {
		t.Fatalf("attempts=%d response items=%d, want 2 attempts and 1 item", txMgr.attempts, len(out.UpdatedItems))
	}
}

// A replayed document mutation (same reference) is a full no-op: the level is
// not moved again and no second movement is written.
func TestAtomicStockUpdate_ReplayIsNoOp(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	var stockUpdatedEvents int
	svc.(*DefaultService).deps.EventBus.Subscribe(events.StockUpdated, "stock-replay-test", func(context.Context, events.Event) error {
		stockUpdatedEvents++
		return nil
	})
	sale := types.AtomicStockUpdateRequest{
		MovementType: "sale", ReferenceID: "sale-1",
		Items: []types.StockUpdateItem{
			{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -2},
			// A second line of the same product in the same sale is one movement.
			{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -1},
		},
	}
	for i := 0; i < 2; i++ {
		if _, err := svc.AtomicStockUpdate(ctx, sale); err != nil {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if got := onHand(t, repo, "sl-src"); got != 7 {
		t.Fatalf("on-hand after replay = %v, want 7", got)
	}
	movements, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "sale-1"}, 10, 0)
	if err != nil || len(movements) != 1 {
		t.Fatalf("movements = %d (%v), want 1", len(movements), err)
	}
	if stockUpdatedEvents != 1 {
		t.Fatalf("stock.updated events = %d, want 1", stockUpdatedEvents)
	}
}

func TestAtomicStockUpdate_PartialReplayPublishesOnlyNewMovement(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	var published []events.Event
	svc.(*DefaultService).deps.EventBus.Subscribe(events.StockUpdated, "partial-replay-test", func(_ context.Context, event events.Event) error {
		published = append(published, event)
		return nil
	})
	req := types.AtomicStockUpdateRequest{
		MovementType: "adjustment", ReferenceID: "adjustment-1",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 2}},
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatalf("first update: %v", err)
	}
	req.Items = append(req.Items, types.StockUpdateItem{ProductID: "p1", WarehouseID: "w-dst", QuantityChange: 3})
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatalf("partial replay: %v", err)
	}
	if len(published) != 2 {
		t.Fatalf("stock.updated events = %d, want 2", len(published))
	}
	if published[1].Payload["warehouse_id"] != "w-dst" || published[1].EntityID != "p1" {
		t.Fatalf("partial replay event = %v about %q, want only w-dst about p1", published[1].Payload, published[1].EntityID)
	}
}

// stock.updated is about the product that moved: one event per product and
// warehouse, with the product id as the record and the quantities before and
// after the move, so a workflow narrowed to products starts and `{{entity.id}}`
// and `{{entity.name}}` resolve.
func TestAtomicStockUpdate_PublishesOneEventPerProductAndWarehouse(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	repo.Seed("Product", map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "name": "Rice 5 kg", "cost_price": 0.0})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-p2", "tenant_id": "t1", "company_id": "c1", "product_id": "p2", "warehouse_id": "w-src",
		"quantity_on_hand": 20.0, "quantity_available": 20.0,
	})
	var published []events.Event
	svc.(*DefaultService).deps.EventBus.Subscribe(events.StockUpdated, "per-product-test", func(_ context.Context, event events.Event) error {
		published = append(published, event)
		return nil
	})
	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "sale", ReferenceID: "sale-2",
		Items: []types.StockUpdateItem{
			{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -2},
			{ProductID: "p2", WarehouseID: "w-src", QuantityChange: -3},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(published) != 2 {
		t.Fatalf("stock.updated events = %d, want one per product", len(published))
	}
	byProduct := map[string]events.Event{}
	for _, event := range published {
		byProduct[event.EntityID] = event
	}
	rice, ok := byProduct["p2"]
	if !ok {
		t.Fatalf("no event about p2: %v", published)
	}
	payload := rice.Payload
	if payload["entity_type"] != "Product" || payload["name"] != "Rice 5 kg" || payload["warehouse_id"] != "w-src" {
		t.Fatalf("payload = %v, want the product named and typed", payload)
	}
	if payload["quantity_before"] != 20.0 || payload["quantity_after"] != 17.0 || payload["quantity_change"] != -3.0 || payload["movement_type"] != "sale" {
		t.Fatalf("payload quantities = %v, want 20 → 17 by -3 (sale)", payload)
	}
	if payload["reference_type"] == nil || payload["reference_id"] != "sale-2" {
		t.Fatalf("payload reference = %v/%v, want the sale", payload["reference_type"], payload["reference_id"])
	}
}

func TestAtomicStockUpdate_ReplayWithChangedQuantityFails(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	req := types.AtomicStockUpdateRequest{
		MovementType: "sale", ReferenceID: "sale-quantity-change",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -2}},
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatalf("first update: %v", err)
	}
	req.Items[0].QuantityChange = -3
	if _, err := svc.AtomicStockUpdate(ctx, req); !apperr.IsBadRequest(err) {
		t.Fatalf("changed replay error = %v, want validation error", err)
	}
	if got := onHand(t, repo, "sl-src"); got != 8 {
		t.Fatalf("on-hand after rejected replay = %v, want 8", got)
	}
}

func TestAtomicStockUpdate_ReceiptReplayWithChangedCostFails(t *testing.T) {
	for _, initialCost := range []float64{0, 3} {
		svc, repo, ctx := transferTestService(t)
		repo.ListFilterFunc = filterInventoryList
		if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 4.0}); err != nil {
			t.Fatal(err)
		}
		req := types.AtomicStockUpdateRequest{
			MovementType: "goods_receipt", ReferenceID: "gr-cost-replay",
			Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 2, UnitCost: initialCost}},
		}
		if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
			t.Fatalf("first receipt at %v: %v", initialCost, err)
		}
		firstProduct, err := repo.Get(ctx, "Product", "p1")
		if err != nil {
			t.Fatal(err)
		}
		req.Items[0].UnitCost = 5
		if _, err := svc.AtomicStockUpdate(ctx, req); !apperr.IsBadRequest(err) {
			t.Fatalf("changed receipt cost %v -> 5: %v", initialCost, err)
		}
		product, err := repo.Get(ctx, "Product", "p1")
		if err != nil || product["cost_price"] != firstProduct["cost_price"] || onHand(t, repo, "sl-src") != 12 {
			t.Fatalf("replay changed stock or cost: %+v, %v", product, err)
		}
	}
}

func TestAtomicStockUpdate_InboundReplayWithChangedCostFails(t *testing.T) {
	for _, movementType := range []string{"return_restock", "transfer_in"} {
		t.Run(movementType, func(t *testing.T) {
			svc, repo, ctx := transferTestService(t)
			repo.ListFilterFunc = filterInventoryList
			req := types.AtomicStockUpdateRequest{
				MovementType: movementType, ReferenceID: movementType + "-cost-replay",
				Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 2, UnitCost: 3}},
			}
			if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
				t.Fatalf("first inbound movement: %v", err)
			}
			if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
				t.Fatalf("unchanged inbound replay: %v", err)
			}
			req.Items[0].UnitCost = 5
			if _, err := svc.AtomicStockUpdate(ctx, req); !apperr.IsBadRequest(err) {
				t.Fatalf("changed inbound cost: got %v, want validation error", err)
			}
			if got := onHand(t, repo, "sl-src"); got != 12 {
				t.Fatalf("stock changed after rejected replay: %v", got)
			}
		})
	}
}

func TestAtomicStockUpdate_InboundReplayWithoutProvidedCost(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 4.0}); err != nil {
		t.Fatal(err)
	}
	req := types.AtomicStockUpdateRequest{
		MovementType: "return_restock", ReferenceID: "return-average-cost-replay",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 2}},
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatalf("first inbound movement: %v", err)
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatalf("replay without provided cost: %v", err)
	}
	if got := onHand(t, repo, "sl-src"); got != 12 {
		t.Fatalf("on-hand after replay = %v, want 12", got)
	}
}

// Every movement carries a cost: an acquisition its own, anything else the
// average it moved at (COGS and returns read it).
func TestAtomicStockUpdate_StampsAverageCostOnIssues(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 4.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "sale", ReferenceID: "sale-2",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -2}},
	}); err != nil {
		t.Fatal(err)
	}
	rows, _, _ := repo.List(ctx, "StockMovement", nil, 10, 0)
	if len(rows) != 1 || rows[0]["unit_cost"] != 4.0 {
		t.Fatalf("movement = %v, want unit_cost 4", rows)
	}
}

func TestAtomicStockUpdate_ZeroCostReceiptDilutesAverage(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 4.0}); err != nil {
		t.Fatal(err)
	}
	req := types.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: "free-receipt",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 10, UnitCost: 0}},
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatal(err)
	}
	product, err := repo.Get(ctx, "Product", "p1")
	if err != nil || product["cost_price"] != 2.0 {
		t.Fatalf("product cost = %v, %v, want 2", product["cost_price"], err)
	}
	rows, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "free-receipt"}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0]["unit_cost"] != 0.0 || rows[0]["total_value"] != 0.0 {
		t.Fatalf("free receipt movement = %+v, %v", rows, err)
	}
	if got := onHand(t, repo, "sl-src"); got != 20 {
		t.Fatalf("stock on hand = %v, want 20", got)
	}
}

func TestAtomicStockUpdate_MergedReceiptIncludesFreeUnitsInCost(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"cost_price": 4.0}); err != nil {
		t.Fatal(err)
	}
	req := types.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: "mixed-cost-receipt",
		Items: []types.StockUpdateItem{
			{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 5, UnitCost: 0},
			{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 5, UnitCost: 10},
		},
	}
	if _, err := svc.AtomicStockUpdate(ctx, req); err != nil {
		t.Fatal(err)
	}
	product, err := repo.Get(ctx, "Product", "p1")
	if err != nil || product["cost_price"] != 4.5 {
		t.Fatalf("product cost = %v, %v, want 4.5", product["cost_price"], err)
	}
	rows, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "mixed-cost-receipt"}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0]["unit_cost"] != 5.0 || rows[0]["total_value"] != 50.0 {
		t.Fatalf("merged receipt movement = %+v, %v", rows, err)
	}
	if got := onHand(t, repo, "sl-src"); got != 20 {
		t.Fatalf("stock on hand = %v, want 20", got)
	}
}

// Only known movement types move stock: an unknown or missing type is refused
// before anything is written.
func TestAtomicStockUpdate_RejectsUnknownMovementType(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	for _, movementType := range []string{"", "correction", "cost_update"} {
		_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
			MovementType: movementType, ReferenceID: "ref-" + movementType,
			Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: 5}},
		})
		if apperr.ToCode(err) != apperr.CodeValidation {
			t.Fatalf("movement type %q: want validation error, got %v", movementType, err)
		}
	}
	if got := onHand(t, repo, "sl-src"); got != 10 {
		t.Fatalf("on-hand = %v, want 10", got)
	}
}

// A product with variants holds stock per variant: a line without its
// variant is refused, and a variant line moves only the variant's row.
func TestAtomicStockUpdate_StockPerVariant(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	repo.Seed("SystemSetting", map[string]any{
		"id": "inv-neg-off", "tenant_id": "t1", "company_id": "c1",
		"category": "inventory", "setting_key": "negative_stock", "setting_value": false,
	})
	repo.Seed("Product", map[string]any{"id": "p-var", "tenant_id": "t1", "company_id": "c1"})
	for _, v := range []string{"v-red", "v-blue"} {
		repo.Seed("ProductVariant", map[string]any{"id": v, "tenant_id": "t1", "company_id": "c1", "product_id": "p-var"})
	}
	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: "gr-1",
		Items: []types.StockUpdateItem{{ProductID: "p-var", WarehouseID: "w-src", QuantityChange: 5}},
	})
	if apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("line without a variant: want validation error, got %v", err)
	}
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "goods_receipt", ReferenceID: "gr-2",
		Items: []types.StockUpdateItem{
			{ProductID: "p-var", VariantID: "v-red", WarehouseID: "w-src", QuantityChange: 5},
			{ProductID: "p-var", VariantID: "v-blue", WarehouseID: "w-src", QuantityChange: 2},
		},
	}); err != nil {
		t.Fatal(err)
	}
	for variant, want := range map[string]float64{"v-red": 5, "v-blue": 2} {
		level, err := svc.GetStockLevel(ctx, types.StockKey{ProductID: "p-var", VariantID: variant, WarehouseID: "w-src"})
		if err != nil || level == nil || level.QuantityOnHand != want {
			t.Fatalf("%s level = %+v (%v), want %v", variant, level, err, want)
		}
	}
	_, err = svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "sale", ReferenceID: "sale-v",
		Items: []types.StockUpdateItem{{ProductID: "p-var", VariantID: "v-blue", WarehouseID: "w-src", QuantityChange: -3}},
	})
	if apperr.HTTPStatus(err) != 422 {
		t.Fatalf("selling 3 of 2 blue: want insufficient stock, got %v", err)
	}
}

// A variant sells past zero while its product and the company allow it; a
// variant that opts out stops at zero.
func TestAtomicStockUpdate_VariantAllowsNegativeStock(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	repo.Seed("Product", map[string]any{"id": "p-neg", "tenant_id": "t1", "company_id": "c1", "allow_negative_stock": true})
	repo.Seed("ProductVariant", map[string]any{
		"id": "v-neg", "tenant_id": "t1", "company_id": "c1", "product_id": "p-neg", "allow_negative_stock": true,
	})
	repo.Seed("ProductVariant", map[string]any{
		"id": "v-pos", "tenant_id": "t1", "company_id": "c1", "product_id": "p-neg", "allow_negative_stock": false,
	})
	sell := func(variant string) error {
		_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
			MovementType: "sale", ReferenceID: "sale-" + variant,
			Items: []types.StockUpdateItem{{ProductID: "p-neg", VariantID: variant, WarehouseID: "w-src", QuantityChange: -2}},
		})
		return err
	}
	if err := sell("v-neg"); err != nil {
		t.Fatalf("variant allowing negative stock: %v", err)
	}
	err := sell("v-pos")
	if apperr.HTTPStatus(err) != 422 {
		t.Fatalf("variant without negative stock: want insufficient stock, got %v", err)
	}
	// The product already allows it: the message points at the variant.
	if !strings.Contains(err.Error(), "allow negative stock on the variant") {
		t.Fatalf("variant refusal should name the variant setting, got %q", err)
	}
}

// The movement list is searched by product, warehouse and document number, so
// a movement stores them.
func TestAtomicStockUpdateRecordsSearchableNames(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	if _, err := repo.Update(ctx, "Product", "p1", map[string]any{"name": "Linen shirt"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		MovementType: "adjustment", ReferenceType: "stock_adjustment", ReferenceID: "adj-1", ReferenceNumber: "ADJ-0001",
		Items: []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w-src", QuantityChange: -1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := repo.List(ctx, "StockMovement", map[string]any{"reference_id": "adj-1"}, 10, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("movements = %v, err = %v", rows, err)
	}
	if m := rows[0]; m["product_name"] != "Linen shirt" || m["warehouse_name"] != "w-src" || m["reference_number"] != "ADJ-0001" {
		t.Fatalf("movement names = %v / %v / %v", m["product_name"], m["warehouse_name"], m["reference_number"])
	}

	// A sale, return, void or goods receipt arrives through the stock port,
	// which names the document on each line.
	_, err = svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		Items: []types.StockUpdateItem{{
			ProductID: "p1", WarehouseID: "w-src", QuantityChange: -1,
			MovementType: "sale", ReferenceID: "sale-1", ReferenceNumber: "S-000042",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err = repo.List(ctx, "StockMovement", map[string]any{"reference_id": "sale-1"}, 10, 0)
	if err != nil || len(rows) != 1 || rows[0]["reference_number"] != "S-000042" {
		t.Fatalf("sale movement = %v, err = %v; want reference_number S-000042", rows, err)
	}
}
