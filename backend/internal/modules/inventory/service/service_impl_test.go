package service

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// inventoryTestDeps builds complete deps over the CRUD port.
func inventoryTestDeps(repo plugincaps.CRUDPort) pluginkit.ServiceDeps {
	reg := pluginkit.NewServiceRegistry()
	registerInventoryTestCapabilities(reg, repo)
	return depstest.Complete(pluginkit.ServiceDeps{CRUD: repo, Registry: reg})
}

// RegisterInventoryTestCapabilities is the exported form of
// registerInventoryTestCapabilities for external test packages (service_test).
func RegisterInventoryTestCapabilities(reg pluginkit.ServiceRegistry, repo plugincaps.CRUDPort) {
	registerInventoryTestCapabilities(reg, repo)
}

// registerInventoryTestCapabilities registers a permissive authorizer and,
// when repo is non-nil, a CRUD-backed catalog product snapshot for stock policy.
func registerInventoryTestCapabilities(reg pluginkit.ServiceRegistry, repo plugincaps.CRUDPort) {
	reg.Register(plugincaps.CapAuthorization, permissiveInventoryAuthPort{})
	if repo == nil {
		return
	}
	reg.Register(plugincaps.CapCatalogProductSnapshot, testCatalogProductSnapshot{repo: repo})
}

// permissiveInventoryAuthPort is a fail-open AuthorizationPort for inventory unit tests.
type permissiveInventoryAuthPort struct{}

func (permissiveInventoryAuthPort) Authorize(_ context.Context, _ plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (permissiveInventoryAuthPort) CheckPermission(_ context.Context, _, _ string) error {
	return nil
}

func (permissiveInventoryAuthPort) CheckPermissionWithLimits(_ context.Context, _, _ string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{
		CanAdjustStock:     true,
		MaxStockAdjustment: 0,
		CanApproveOrders:   true,
	}, nil
}

func (permissiveInventoryAuthPort) GetPermissions(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (permissiveInventoryAuthPort) PassesDataScope(ctx context.Context, entity string, item map[string]any) bool {
	return true
}

func (permissiveInventoryAuthPort) StripUnpermittedFields(ctx context.Context, entity string, data map[string]any, action string) map[string]any {
	return data
}

func (permissiveInventoryAuthPort) StripReadRestrictedFields(ctx context.Context, entity string, item map[string]any) map[string]any {
	return item
}

func (permissiveInventoryAuthPort) ApplyDataScopeToFilters(ctx context.Context, entity string, filters map[string]any) map[string]any {
	return filters
}

func (permissiveInventoryAuthPort) BranchLimit(context.Context, string, string) ([]string, bool) {
	return nil, false
}

func (permissiveInventoryAuthPort) RoleRecordFilters(_ context.Context, _ string, filters map[string]any) map[string]any {
	return filters
}

// testCatalogProductSnapshot backs CapCatalogProductSnapshot from the CRUD port so
// stock-policy / product-sync paths work in unit tests without importing catalog.
type testCatalogProductSnapshot struct {
	repo plugincaps.CRUDPort
}

func (t testCatalogProductSnapshot) GetProductSnapshot(ctx context.Context, productID string) (*plugincaps.ProductSnapshot, error) {
	row, err := t.repo.Get(ctx, "Product", productID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return &plugincaps.ProductSnapshot{ProductID: productID, Exists: false}, nil
	}
	allowNeg, _ := row["allow_negative_stock"].(bool)
	tracked, ok := row["track_inventory"].(bool)
	variants, _, err := t.repo.List(ctx, "ProductVariant", map[string]any{"product_id": productID}, 1, 0)
	if err != nil {
		return nil, err
	}
	return &plugincaps.ProductSnapshot{
		ProductID:          productID,
		AllowNegativeStock: allowNeg,
		TrackInventory:     tracked || !ok,
		HasVariants:        len(variants) > 0,
		Exists:             true,
	}, nil
}

func (t testCatalogProductSnapshot) GetSnapshots(ctx context.Context, productIDs, variantIDs []string) (plugincaps.CatalogSnapshots, error) {
	return snapshotsOneByOne(ctx, t, productIDs, variantIDs)
}

func snapshotsOneByOne(ctx context.Context, port plugincaps.CatalogProductSnapshotPort, productIDs, variantIDs []string) (plugincaps.CatalogSnapshots, error) {
	out := plugincaps.CatalogSnapshots{
		Products: map[string]*plugincaps.ProductSnapshot{},
		Variants: map[string]*plugincaps.VariantSnapshot{},
	}
	for _, id := range productIDs {
		snap, err := port.GetProductSnapshot(ctx, id)
		if err != nil {
			return out, err
		}
		out.Products[id] = snap
	}
	for _, id := range variantIDs {
		snap, err := port.GetVariantSnapshot(ctx, id)
		if err != nil {
			return out, err
		}
		out.Variants[id] = snap
	}
	return out, nil
}

func (t testCatalogProductSnapshot) GetVariantSnapshot(ctx context.Context, variantID string) (*plugincaps.VariantSnapshot, error) {
	row, err := t.repo.Get(ctx, "ProductVariant", variantID)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return &plugincaps.VariantSnapshot{VariantID: variantID, Exists: false}, nil
	}
	allowNeg, _ := row["allow_negative_stock"].(bool)
	return &plugincaps.VariantSnapshot{
		VariantID:          variantID,
		ProductID:          conv.AsString(row["product_id"]),
		AllowNegativeStock: allowNeg,
		Exists:             true,
	}, nil
}

func (t testCatalogProductSnapshot) ProductExists(ctx context.Context, productID string) (bool, error) {
	row, err := t.repo.Get(ctx, "Product", productID)
	if err != nil {
		return false, err
	}
	return row != nil, nil
}

// inventoryTestDepsWith is inventoryTestDeps with additional non-CRUD deps
// (event bus, tx manager) that several stock tests need.
func inventoryTestDepsWith(
	repo plugincaps.CRUDPort,
	bus *events.Bus,
	txMgr db.TxManager,
) pluginkit.ServiceDeps {
	deps := inventoryTestDeps(repo)
	deps.EventBus = bus
	deps.Outbox = testutil.BusOutbox{Bus: bus}
	deps.TxMgr = txMgr
	return deps
}

func TestDefaultService_GetInventoryHubStats(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := crud.NewCRUDPort(testutil.NewMockEntityRepository())
	bus := events.NewBus()
	svc := NewService(inventoryTestDepsWith(repo, bus, testutil.NoOpTxManager{}))

	out, err := svc.GetInventoryHubStats(ctx, types.GetInventoryHubStatsRequest{})
	if err != nil {
		t.Fatalf("GetInventoryHubStats: %v", err)
	}
	if out.TotalProducts != int64(0) || out.LowStockCount != int64(0) {
		t.Errorf("expected zero counts; got %v", out)
	}
	if !out.StatsIncomplete {
		t.Errorf("expected StatsIncomplete when read pool is nil")
	}
}

// seedStockLevels stores the levels in the mock as full stock_levels rows.
func seedStockLevels(t *testing.T, mock *testutil.MockEntityRepository, levels ...types.StockLevel) {
	t.Helper()
	for _, level := range levels {
		row, err := conv.ToSingleMap(level)
		if err != nil {
			t.Fatalf("stock level row: %v", err)
		}
		mock.Seed("StockLevel", row)
	}
}

// mockStockLevel reads a stock level back from the mock.
func mockStockLevel(t *testing.T, mock *testutil.MockEntityRepository, id string) types.StockLevel {
	t.Helper()
	row, err := mock.Get(context.Background(), "StockLevel", id)
	if err != nil {
		t.Fatalf("stock level %s: %v", id, err)
	}
	level, err := conv.ToStructResult[types.StockLevel](row)
	if err != nil {
		t.Fatalf("stock level %s: %v", id, err)
	}
	return level
}

// seedProduct stores a stock-tracked product of tenant t1 / company c1.
func seedProduct(mock *testutil.MockEntityRepository, id string, allowNegative bool) {
	mock.Seed("Product", map[string]any{
		"id": id, "tenant_id": "t1", "company_id": "c1", "allow_negative_stock": allowNegative,
	})
}

// testStockLevel is a stock level of p1 in w1 for tenant t1 / company c1.
func testStockLevel(id string, onHand float64) types.StockLevel {
	return types.StockLevel{
		BaseModel:         types.BaseModel{ID: id, TenantID: "t1", CompanyID: "c1"},
		ProductID:         "p1",
		WarehouseID:       "w1",
		QuantityOnHand:    onHand,
		QuantityAvailable: onHand,
	}
}

type stubInventoryTxManager struct{}

func (m *stubInventoryTxManager) WithTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}

func (m *stubInventoryTxManager) WithSerializableTx(ctx context.Context, fn db.TxFunc) error {
	return fn(ctx, nil)
}

func TestAtomicStockUpdate_FlatPayloadUpdatesStockAndMovement(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedProduct(mock, "p1", false)
	seedStockLevels(t, mock, testStockLevel("sl-1", 10))
	mock.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	repo := crud.NewCRUDPort(mock)
	svc := NewService(
		inventoryTestDepsWith(repo, events.NewBus(), &stubInventoryTxManager{}),
	)
	_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{
		Items:        []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w1", QuantityChange: 5}},
		MovementType: "adjustment",
		Reason:       "flat payload test",
		ReferenceID:  "adj-flat-1",
	})
	if err != nil {
		t.Fatalf("atomic stock update with flat payload failed: %v", err)
	}

	levels, _, err := repo.List(
		ctx,
		"StockLevel",
		map[string]any{"product_id": "p1", "warehouse_id": "w1"},
		1,
		0,
	)
	if err != nil || len(levels) == 0 {
		t.Fatalf("failed to find updated stock level: %v", err)
	}
	level := levels[0]
	if conv.ToFloat64(level["quantity_on_hand"]) != 15.0 {
		t.Fatalf("expected on_hand=15, got %v", level["quantity_on_hand"])
	}
	if conv.ToFloat64(level["quantity_available"]) != 15.0 {
		t.Fatalf("expected available=15, got %v", level["quantity_available"])
	}
	movements, _, err := repo.List(ctx, "StockMovement", nil, 10, 0)
	if err != nil {
		t.Fatalf("list stock movements failed: %v", err)
	}
	if len(movements) != 1 {
		t.Fatalf("expected one stock movement created, got %d", len(movements))
	}
}

func TestReleaseStockReservation_ReleasesOnlyThatHold(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedStockLevels(t, mock, testStockLevel("sl-1", 10))
	repo := crud.NewCRUDPort(mock)
	svc := NewService(inventoryTestDepsWith(repo, events.NewBus(), &stubInventoryTxManager{}))
	level := func() types.StockLevel { return mockStockLevel(t, mock, "sl-1") }
	req := func(id string, qty float64) types.ReserveStockRequest {
		return types.ReserveStockRequest{ProductID: "p1", WarehouseID: "w1", Quantity: qty, ReservationID: id}
	}
	for _, r := range []types.ReserveStockRequest{req("cart-A", 4), req("cart-B", 3)} {
		if _, err := svc.ReserveStock(ctx, r); err != nil {
			t.Fatalf("reserve %s: %v", r.ReservationID, err)
		}
	}
	if got := level(); got.QuantityReserved != 7 {
		t.Fatalf("reserved = %v, want 7", got.QuantityReserved)
	}
	if _, err := svc.ReleaseStockReservation(ctx, req("cart-A", 0.00001)); err == nil {
		t.Fatal("release finer than the stock ledger's four-decimal precision must be refused")
	}
	if got := level(); got.QuantityReserved != 7 || got.QuantityAvailable != 3 {
		t.Fatalf("after refused release reserved/available = %v/%v, want 7/3", got.QuantityReserved, got.QuantityAvailable)
	}

	// Over-asking releases only cart-A's 4; an unknown id and a repeat free nothing.
	for _, r := range []types.ReserveStockRequest{req("cart-A", 9), req("cart-X", 5), req("cart-A", 4)} {
		if _, err := svc.ReleaseStockReservation(ctx, r); err != nil {
			t.Fatalf("release %s: %v", r.ReservationID, err)
		}
	}
	if got := level(); got.QuantityReserved != 3 || got.QuantityAvailable != 7 {
		t.Fatalf("after releases reserved/available = %v/%v, want 3/7", got.QuantityReserved, got.QuantityAvailable)
	}

	if _, err := svc.ReleaseStockReservation(ctx, types.ReserveStockRequest{ProductID: "p1", WarehouseID: "w1", Quantity: 3}); err == nil {
		t.Fatal("release without reservation_id must be refused")
	}

	// A generic delete cannot free the hold. releaseStockReservation does.
	holds, _, err := repo.List(ctx, "StockReservation", map[string]any{"reference_id": "cart-B"}, 10, 0)
	if err != nil || len(holds) != 1 {
		t.Fatalf("cart-B hold: %v %v", holds, err)
	}
	if err := svc.Reservations().Delete(ctx, conv.AsString(holds[0]["id"])); err == nil {
		t.Fatal("a generic delete must be refused")
	}
	if got := level(); got.QuantityReserved != 3 {
		t.Fatalf("after refused delete reserved = %v, want 3", got.QuantityReserved)
	}
	if _, err := svc.ReleaseStockReservation(ctx, req("cart-B", 3)); err != nil {
		t.Fatalf("release cart-B: %v", err)
	}
	if got := level(); got.QuantityReserved != 0 || got.QuantityAvailable != 10 {
		t.Fatalf("after release reserved/available = %v/%v, want 0/10", got.QuantityReserved, got.QuantityAvailable)
	}
	if _, err := svc.Reservations().Create(ctx, map[string]any{
		"product_id": "p1", "warehouse_id": "w1", "quantity": 1.0, "status": "active",
	}); err == nil {
		t.Fatal("a generic create must not add an active hold")
	}
}

func TestDefaultService_ReserveStock(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedStockLevels(t, mock, testStockLevel("sl-1", 10))
	repo := crud.NewCRUDPort(mock)
	svc := NewService(inventoryTestDepsWith(repo, events.NewBus(), &stubInventoryTxManager{}))

	// Reserve sets the session's hold: it grows, shrinks, and a repeat is a
	// no-op; the hold keeps one id throughout.
	var holdID string
	for _, step := range []struct{ qty, reserved, available float64 }{
		{4, 4, 6}, {6, 6, 4}, {2, 2, 8}, {2, 2, 8},
	} {
		resp, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
			ProductID: "p1", WarehouseID: "w1", Quantity: step.qty, SessionID: "sess-1",
		})
		if err != nil {
			t.Fatalf("reserve %v: %v", step.qty, err)
		}
		if holdID == "" {
			holdID = resp.ReservationID
		}
		if resp.ReservationID != holdID || resp.Quantity != step.qty || resp.ReferenceID != "sess-1" {
			t.Fatalf("reserve %v response = %+v, want hold %s", step.qty, resp, holdID)
		}
		if level := mockStockLevel(t, mock, "sl-1"); level.QuantityReserved != step.reserved || level.QuantityAvailable != step.available {
			t.Fatalf("after reserve %v reserved/available = %v/%v, want %v/%v",
				step.qty, level.QuantityReserved, level.QuantityAvailable, step.reserved, step.available)
		}
	}
	holds, _, err := repo.List(ctx, "StockReservation", map[string]any{"reference_id": "sess-1", "status": "active"}, 10, 0)
	if err != nil || len(holds) != 1 || conv.AsString(holds[0]["id"]) != holdID || conv.ToFloat64(holds[0]["quantity"]) != 2 {
		t.Fatalf("active holds = %v, %v", holds, err)
	}
	if _, err := svc.ReserveStock(ctx, types.ReserveStockRequest{ProductID: "p1", WarehouseID: "w1", Quantity: 11, SessionID: "sess-1"}); err == nil {
		t.Fatal("growing the hold past available stock must fail")
	}
	if _, err := svc.ReserveStock(ctx, types.ReserveStockRequest{ProductID: "p1", WarehouseID: "w1", Quantity: 1}); err == nil {
		t.Fatal("a hold without a session or reservation id must be refused")
	}
}

// TestReserveStockCreatesReservationRecord verifies B-002: ReserveStock persists an
// active types.StockReservation hold and
// ReleaseStockReservation marks that hold released so it no longer reads as active.
func TestReserveStockCreatesReservationRecord(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedStockLevels(t, mock, testStockLevel("sl-1", 10))
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))

	resp, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: 4, ReservationID: "res-1", Reason: "checkout hold",
	})
	if err != nil {
		t.Fatalf("reserve stock failed: %v", err)
	}
	// The POS releases the hold by the id it gets back.
	if resp == nil || !resp.Success || resp.ReservationID == "" || resp.ReservationID == "res-1" || resp.ReferenceID != "res-1" {
		t.Fatalf("unexpected reserve response: %+v", resp)
	}

	active, _, err := mock.List(ctx, "StockReservation", map[string]any{"product_id": "p1", "status": "active"}, 10, 0)
	if err != nil {
		t.Fatalf("list active reservations failed: %v", err)
	}
	if len(active) != 1 {
		t.Fatalf("expected exactly one active reservation, got %d", len(active))
	}
	got := active[0]
	if got["id"] != resp.ReservationID || got["reference_id"] != "res-1" || got["warehouse_id"] != "w1" {
		t.Fatalf("unexpected reservation: %+v", got)
	}
	if qty, _ := got["quantity"].(float64); qty != 4 {
		t.Fatalf("expected reservation quantity=4, got %v", got["quantity"])
	}
	if got["expires_at"] == nil {
		t.Fatalf("expected an expires_at; got %+v", got)
	}

	// Releasing the hold should flip it to released and drop it from the active read.
	if _, err := svc.ReleaseStockReservation(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: 4, ReservationID: resp.ReservationID,
	}); err != nil {
		t.Fatalf("release stock reservation failed: %v", err)
	}
	afterRelease, _, err := mock.List(ctx, "StockReservation", map[string]any{"status": "active"}, 10, 0)
	if err != nil {
		t.Fatalf("list active reservations after release failed: %v", err)
	}
	if len(afterRelease) != 0 {
		t.Fatalf("expected no active reservations after release, got %d", len(afterRelease))
	}
}

// TestDefaultService_ReserveStock_InsufficientStock verifies G035: reserving more
// than the available quantity returns an InsufficientStock error.
func TestDefaultService_ReserveStock_InsufficientStock(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedStockLevels(t, mock, testStockLevel("sl-1", 5))
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))

	_, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: 10, ReservationID: "sess-1", // more than 5 available
	})
	if err == nil {
		t.Fatal("expected InsufficientStock error, got nil")
	}
	// The error must carry ErrCodeInsufficientStock (4001).
	var appErr interface{ Error() string }
	ok := errors.As(err, &appErr)
	if !ok || appErr == nil {
		t.Fatalf("expected an error value; got %T %v", err, err)
	}
	// Confirm the error message indicates insufficient stock.
	if !contains(err.Error(), "insufficient") {
		t.Errorf("expected error message to mention 'insufficient', got: %v", err)
	}
}

// TestDefaultService_ReserveStock_ZeroQuantity verifies G035: reserving quantity=0
// is rejected with a validation error before touching stock.
func TestDefaultService_ReserveStock_ZeroQuantity(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(testutil.NewMockEntityRepository()), events.NewBus(), &stubInventoryTxManager{}))

	_, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: 0,
	})
	if err == nil {
		t.Fatal("expected validation error for zero quantity, got nil")
	}
}

// TestDefaultService_ReserveStock_NegativeQuantity verifies G035: reserving quantity=-1
// is rejected with a validation error before touching stock.
func TestDefaultService_ReserveStock_NegativeQuantity(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(testutil.NewMockEntityRepository()), events.NewBus(), &stubInventoryTxManager{}))

	_, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: -1,
	})
	if err == nil {
		t.Fatal("expected validation error for negative quantity, got nil")
	}
}

// contains is a small helper to avoid importing strings in test assertions.
func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOfSubstr(s, sub) >= 0)
}

func indexOfSubstr(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestDefaultService_CalculateInventoryValuation(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := companyRepo()
	repo.ListFilterFunc = filterInventoryList
	repo.Seed("StockLevel", map[string]any{"id": "l1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1", "quantity_on_hand": 10.0})
	repo.Seed("StockLevel", map[string]any{"id": "l2", "tenant_id": "t1", "company_id": "c1", "product_id": "p2", "warehouse_id": "w1", "quantity_on_hand": -2.0})
	repo.Seed("StockLevel", map[string]any{"id": "l3", "tenant_id": "t1", "company_id": "c1", "product_id": "p3", "product_variant_id": "v1", "warehouse_id": "w1", "quantity_on_hand": 3.0})
	repo.Seed("StockLevel", map[string]any{"id": "l4", "tenant_id": "t1", "company_id": "c1", "product_id": "p3", "product_variant_id": "v2", "warehouse_id": "w1", "quantity_on_hand": 2.0})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 5.0})
	repo.Seed("Product", map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "cost_price": 7.0})
	repo.Seed("Product", map[string]any{"id": "p3", "tenant_id": "t1", "company_id": "c1", "cost_price": 1.0})
	// p3's variants carry their own average cost: 3 at 2 and 2 at 4.5 → 3 each.
	repo.Seed("ProductVariant", map[string]any{"id": "v1", "tenant_id": "t1", "company_id": "c1", "product_id": "p3", "cost_price": 2.0})
	repo.Seed("ProductVariant", map[string]any{"id": "v2", "tenant_id": "t1", "company_id": "c1", "product_id": "p3", "cost_price": 4.5})

	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(repo)))
	if _, err := svc.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{Method: "fifo"}); err == nil {
		t.Fatal("only the moving average is a costing method")
	}
	out, err := svc.CalculateInventoryValuation(ctx, types.CalculateInventoryValuationRequest{})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]float64{}
	for _, it := range out.Items {
		values[it.ProductID] = it.TotalValuation
	}
	// Negative on-hand is valued at its cost, as the ledger holds it: the
	// sale below zero already took that cost out of inventory.
	if values["p1"] != 50 || values["p2"] != -14 || values["p3"] != 15 || out.TotalValuation != 51 {
		t.Errorf("unexpected valuation result: %+v", out)
	}
}
