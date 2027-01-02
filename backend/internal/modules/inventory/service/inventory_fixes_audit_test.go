package service

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type inBoundGuardCRUD struct {
	plugincaps.CRUDPort
	t         *testing.T
	lockOrder []string
	maxSeenIn int
}

func (g *inBoundGuardCRUD) assertInBound(filters map[string]any) {
	for k, raw := range filters {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		inVal, has := m["$in"]
		if !has {
			continue
		}
		n := 0
		switch list := inVal.(type) {
		case []string:
			n = len(list)
		case []any:
			n = len(list)
		}
		if n > g.maxSeenIn {
			g.maxSeenIn = n
		}
		if n > valuationIDChunk {
			g.t.Fatalf("filter %q exceeded %d-item $in chunk cap: got %d", k, valuationIDChunk, n)
		}
	}
}

func (g *inBoundGuardCRUD) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	g.assertInBound(filters)
	return g.CRUDPort.List(ctx, entity, filters, limit, offset)
}

func (g *inBoundGuardCRUD) ListData(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, error) {
	g.assertInBound(filters)
	return g.CRUDPort.ListData(ctx, entity, filters, limit, offset)
}

func (g *inBoundGuardCRUD) ListForUpdate(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	g.assertInBound(filters)
	g.lockOrder = append(g.lockOrder, entity)
	return g.CRUDPort.ListForUpdate(ctx, entity, filters, limit, offset)
}

func TestInventoryFixes_ChunksOver500IDs(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Product", map[string]any{"id": "p-000", "tenant_id": "t1", "company_id": "c1", "cost_price": 4.0})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-0", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p-000", "warehouse_id": "w1", "quantity_on_hand": 2.0,
	})
	repo.Seed("ProductWarehouseSetting", map[string]any{
		"id": "pws-0", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p-000", "warehouse_id": "w1", "reorder_level": 5.0,
	})
	repo.Seed("StockMovement", map[string]any{
		"id": "sm-0", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p-000", "warehouse_id": "w1",
		"reference_type": "sale", "reference_id": "ref-000",
		"quantity": -1.0, "unit_cost": 4.0, "movement_type": "sale",
	})

	spy := &inBoundGuardCRUD{CRUDPort: crud.NewCRUDPort(repo), t: t}
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveInventoryAuthPort{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: spy, Registry: reg, EventBus: events.NewBus()})).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})

	const total = 505
	keys := make([]types.StockKey, total)
	items := make([]stockItem, total)
	cmds := make([]stockMutationCommand, total)
	productIDs := make([]string, total)
	for i := range total {
		pid := fmt.Sprintf("p-%03d", i)
		ref := fmt.Sprintf("ref-%03d", i)
		productIDs[i] = pid
		keys[i] = types.StockKey{ProductID: pid, WarehouseID: "w1"}
		items[i] = stockItem{productID: pid}
		cmds[i] = stockMutationCommand{ProductID: pid, WarehouseID: "w1", ReferenceType: "sale", ReferenceID: ref}
	}

	txCtx := db.ContextWithTx(ctx, &countCompareStubTx{})
	existing, err := svc.existingStockLevels(txCtx, "t1", "c1", keys)
	if err != nil {
		t.Fatalf("existingStockLevels: %v", err)
	}
	if !existing[types.StockKey{ProductID: "p-000", WarehouseID: "w1"}] {
		t.Fatalf("expected seeded stock key p-000 to be present, got %v", existing)
	}

	levels, err := warehouseLevelsOf(ctx, spy, items)
	if err != nil {
		t.Fatalf("warehouseLevelsOf: %v", err)
	}
	if levels[types.StockKey{ProductID: "p-000", WarehouseID: "w1"}].reorder != 5 {
		t.Fatalf("expected p-000 warehouse level reorder=5, got %+v", levels)
	}

	applied, err := svc.batchStockMovementAlreadyApplied(ctx, "t1", "c1", cmds)
	if err != nil {
		t.Fatalf("batchStockMovementAlreadyApplied: %v", err)
	}
	if len(applied) != 1 {
		t.Fatalf("expected 1 applied movement, got %d", len(applied))
	}

	valEngine := NewInventoryValuationEngine(pluginkit.ServiceDeps{CRUD: spy})
	val, err := valEngine.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{
		TenantID: "t1", CompanyID: "c1", ProductIDs: productIDs,
	})
	if err != nil {
		t.Fatalf("CalculateInventoryValuation: %v", err)
	}
	if val.TotalValuation != 8 {
		t.Fatalf("TotalValuation = %v, want 8", val.TotalValuation)
	}
	if spy.maxSeenIn != valuationIDChunk {
		t.Fatalf("expected chunks up to %d, max $in seen = %d", valuationIDChunk, spy.maxSeenIn)
	}
}

func TestLandedCostItem_FallsBackToProductAndZeroCost(t *testing.T) {
	t.Run("variant nil cost inherits parent product cost_price", func(t *testing.T) {
		repo := companyRepo()
		repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 25.0})
		repo.Seed("ProductVariant", map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "cost_price": nil})
		repo.Seed("StockLevel", map[string]any{"id": "sl1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "product_variant_id": "v1", "warehouse_id": "w1", "quantity_on_hand": 2.0})
		repo.Seed("GoodsReceipt", map[string]any{
			"id": "gr1", "tenant_id": "t1", "company_id": "c1", "status": "received",
			"items": []any{map[string]any{"product_id": "p1", "variant_id": "v1", "quantity": 2.0, "total": 50.0, "unit_cost": 25.0}},
		})
		e := landedCostEngine(repo)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
		if _, err := e.AllocateLandedCosts(ctx, landedCostRequest("gr1", "by_quantity", 10)); err != nil {
			t.Fatalf("AllocateLandedCosts variant fallback: %v", err)
		}
		v, _ := repo.Get(ctx, "ProductVariant", "v1")
		if got := conv.ToFloat64(v["cost_price"]); got != 30.0 {
			t.Fatalf("variant cost_price = %v, want 30.0", got)
		}
	})

	t.Run("product nil cost defaults to zero", func(t *testing.T) {
		repo := companyRepo()
		repo.Seed("Product", map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "cost_price": nil})
		repo.Seed("StockLevel", map[string]any{"id": "sl2", "tenant_id": "t1", "company_id": "c1", "product_id": "p2", "warehouse_id": "w1", "quantity_on_hand": 2.0})
		repo.Seed("GoodsReceipt", map[string]any{
			"id": "gr2", "tenant_id": "t1", "company_id": "c1", "status": "received",
			"items": []any{map[string]any{"product_id": "p2", "quantity": 2.0, "total": 0.0, "unit_cost": 0.0}},
		})
		e := landedCostEngine(repo)
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
		if _, err := e.AllocateLandedCosts(ctx, landedCostRequest("gr2", "by_quantity", 10)); err != nil {
			t.Fatalf("AllocateLandedCosts zero fallback: %v", err)
		}
		p, _ := repo.Get(ctx, "Product", "p2")
		if got := conv.ToFloat64(p["cost_price"]); got != 5.0 {
			t.Fatalf("product cost_price = %v, want 5.0", got)
		}
	})
}

func TestSaveWarehouseLevels_RejectsForeignProductAndSavesOwned(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	repo.Seed("Product", map[string]any{"id": "p-owned", "tenant_id": "t1", "company_id": "c1"})
	repo.Seed("Product", map[string]any{"id": "p-other", "tenant_id": "t1", "company_id": "c2"})
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, permissiveInventoryAuthPort{})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: reg, TxMgr: testutil.NoOpTxManager{}, EventBus: events.NewBus(),
	})).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	rl := 4.0

	if _, err := svc.SaveWarehouseLevels(ctx, types.SaveWarehouseLevelsRequest{
		ProductID: "p-other",
		Levels:    []types.WarehouseLevel{{WarehouseID: "w1", ReorderLevel: &rl}},
	}); !apperr.IsNotFound(err) {
		t.Fatalf("expected NotFound for foreign company product, got %v", err)
	}
	res, err := svc.SaveWarehouseLevels(ctx, types.SaveWarehouseLevelsRequest{
		ProductID: "p-owned",
		Levels:    []types.WarehouseLevel{{WarehouseID: "w1", ReorderLevel: &rl}},
	})
	if err != nil || res.Saved != 1 {
		t.Fatalf("expected Saved=1 for owned product, got res=%+v err=%v", res, err)
	}
}

func TestSettleReservationHolds_AvoidsFloatDrift(t *testing.T) {
	repo := companyRepo()
	repo.Seed("StockReservation", map[string]any{
		"id": "h1", "tenant_id": "t1", "company_id": "c1",
		"product_id": "p1", "warehouse_id": "w1", "quantity": 0.3, "status": reservationStatusActive,
	})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	now := time.Now()
	bm := types.NewBaseModel("t1", "c1")
	bm.ID = "h1"
	holds := []types.StockReservation{{BaseModel: bm, ProductID: "p1", WarehouseID: "w1", Quantity: 0.3, Status: reservationStatusActive}}
	if err := svc.settleReservationHolds(ctx, holds, 0.1, reservationStatusReleased, now); err != nil {
		t.Fatal(err)
	}
	if holds[0].Quantity != 0.2 || holds[0].Status != reservationStatusActive {
		t.Fatalf("after partial release: qty=%v status=%s, want 0.2 active", holds[0].Quantity, holds[0].Status)
	}
	if err := svc.settleReservationHolds(ctx, holds, 0.2, reservationStatusReleased, now); err != nil {
		t.Fatal(err)
	}
	if holds[0].Status != reservationStatusReleased || holds[0].ReleasedAt == nil {
		t.Fatalf("after final release: status=%s released=%v, want released", holds[0].Status, holds[0].ReleasedAt)
	}
}

func TestPostAssemblyJournal_BalancesMakeAndUndoImbalance(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Company", map[string]any{"id": "c1", "tenant_id": "t1", "currency": "USD"})
	repo.Seed("Product", map[string]any{"id": "part", "tenant_id": "t1", "company_id": "c1", "inventory_account": plugincaps.RawMaterialsInventoryAccount})
	repo.Seed("Product", map[string]any{"id": "fin", "tenant_id": "t1", "company_id": "c1", "inventory_account": plugincaps.FinishedGoodsInventoryAccount})
	fin := &recordingLandedCostFinance{}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crud.NewCRUDPort(repo), Registry: pluginkit.NewServiceRegistry(),
	})).(*DefaultService)
	svc.finance = fin
	resolved := tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}

	assertBalanced := func(name string, j assemblyJournal, wantAdjDebit, wantAdjCredit float64) {
		t.Helper()
		fin.entries = nil
		if err := svc.postAssemblyJournal(context.Background(), resolved, j); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(fin.entries) != 1 {
			t.Fatalf("%s: entries=%d, want 1", name, len(fin.entries))
		}
		var dr, cr, adjDr, adjCr float64
		for _, l := range fin.entries[0].Lines {
			dr = money.Round(dr+l.Debit, 2)
			cr = money.Round(cr+l.Credit, 2)
			if l.AccountID == inventoryAdjustmentAccount {
				adjDr, adjCr = l.Debit, l.Credit
			}
		}
		if math.Abs(dr-cr) > 1e-9 {
			t.Fatalf("%s: journal unbalanced dr=%v cr=%v lines=%+v", name, dr, cr, fin.entries[0].Lines)
		}
		if adjDr != wantAdjDebit || adjCr != wantAdjCredit {
			t.Fatalf("%s: adjustment debit=%v credit=%v, want dr=%v cr=%v", name, adjDr, adjCr, wantAdjDebit, wantAdjCredit)
		}
	}

	assertBalanced("made under", assemblyJournal{
		key: "k1", reference: assemblyReference, id: "a1", number: "A1", description: "Make",
		parts:      []types.StockUpdateItem{{ProductID: "part", QuantityChange: -1, UnitCost: 10}},
		partsValue: 10.00, finished: "fin", finishedValue: 9.99, made: true,
	}, 0.01, 0)
	assertBalanced("made over", assemblyJournal{
		key: "k2", reference: assemblyReference, id: "a2", number: "A2", description: "Make",
		parts:      []types.StockUpdateItem{{ProductID: "part", QuantityChange: -1, UnitCost: 10}},
		partsValue: 10.00, finished: "fin", finishedValue: 10.01, made: true,
	}, 0, 0.01)
	assertBalanced("undone variance", assemblyJournal{
		key: "k3", reference: assemblyUndoReference, id: "a3", number: "A3", description: "Undo",
		parts:      []types.StockUpdateItem{{ProductID: "part", QuantityChange: 1, UnitCost: 10}},
		partsValue: 10.00, finished: "fin", finishedValue: 12.00, made: false,
	}, 2.00, 0)
}

func TestAdjustStock_RejectsForeignWarehouseBeforePendingApproval(t *testing.T) {
	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 5}})
	repo.Seed("Warehouse", map[string]any{"id": "w-foreign", "tenant_id": "t1", "company_id": "c2", "name": "Other shop"})
	_, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-foreign", ProductID: "p1", WarehouseID: "w-foreign", AdjustmentType: "write_off", Quantity: 20,
	})
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden for foreign warehouse, got %v", err)
	}
	if row, _ := repo.Get(context.Background(), "StockAdjustment", "adj-foreign"); row != nil {
		t.Fatalf("foreign adjustment should not be persisted: %v", row)
	}
}

func TestStockValueAccounts_NilAuthDoesNotPanic(t *testing.T) {
	svc := &DefaultService{deps: pluginkit.ServiceDeps{Registry: pluginkit.NewServiceRegistry()}}
	accounts, err := svc.stockValueAccounts(context.Background(), tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}, "2026-12-31", map[string]float64{"inventory": 5}, 2)
	if err != nil || accounts != nil {
		t.Fatalf("got accounts=%v err=%v, want nil, nil", accounts, err)
	}
}

type countCompareEmptyRows struct{ pgx.Rows }

func (countCompareEmptyRows) Close()                        {}
func (countCompareEmptyRows) Err() error                    { return nil }
func (countCompareEmptyRows) Next() bool                    { return false }
func (countCompareEmptyRows) CommandTag() pgconn.CommandTag { return pgconn.CommandTag{} }

type countCompareFloatRow struct {
	pgx.Rows
	done bool
	val  float64
}

func (r *countCompareFloatRow) Close()                                       {}
func (r *countCompareFloatRow) Err() error                                   { return nil }
func (r *countCompareFloatRow) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *countCompareFloatRow) Next() bool {
	if r.done {
		return false
	}
	r.done = true
	return true
}
func (r *countCompareFloatRow) Values() ([]any, error) { return []any{r.val}, nil }
func (r *countCompareFloatRow) Scan(dest ...any) error {
	*(dest[0].(*float64)) = r.val
	return nil
}

type countCompareStubTx struct {
	pgx.Tx
	queries int
}

func (tx *countCompareStubTx) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	tx.queries++
	if strings.Contains(sql, "AS on_hand") || tx.queries == 1 {
		return &countCompareFloatRow{val: 1}, nil
	}
	return countCompareEmptyRows{}, nil
}

func (tx *countCompareStubTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func TestCompareWithBooks_LocksSerialsBeforeStockLevels(t *testing.T) {
	repo := companyRepo()
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "name": "Phone", "track_serial_numbers": true})
	repo.Seed("SerialNumber", map[string]any{"id": "s1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "serial": "SN-1", "status": "available"})
	spy := &inBoundGuardCRUD{CRUDPort: crud.NewCRUDPort(repo), t: t}
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: spy, Registry: pluginkit.NewServiceRegistry()})).(*DefaultService)
	now := time.Now().UTC()
	lines := []map[string]any{{
		"id": "sci-1", "product_id": "p1", "counted_quantity": 1.0,
		"counted_at": now, "counted_by": "u1", "serial_numbers": []string{"SN-1"},
	}}
	tx := &countCompareStubTx{}
	if err := svc.compareWithBooks(context.Background(), tx, tenant.ResolvedScope{Scope: tenant.Scope{TenantID: "t1", CompanyID: "c1"}}, "w1", lines, now); err != nil {
		t.Fatalf("compareWithBooks: %v", err)
	}
	serialIdx := slices.Index(spy.lockOrder, "SerialNumber")
	stockIdx := slices.Index(spy.lockOrder, "StockLevel")
	if serialIdx < 0 || stockIdx < 0 || serialIdx >= stockIdx {
		t.Fatalf("expected SerialNumber locked before StockLevel, got order %v", spy.lockOrder)
	}
}
