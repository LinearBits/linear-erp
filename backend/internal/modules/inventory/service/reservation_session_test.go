package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
)

// A POS reserve without a warehouse holds stock in the register's warehouse,
// else in the company's default warehouse.
func TestReserveStock_DefaultsToRegisterThenCompanyWarehouse(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	level := func(id, wh string) types.StockLevel {
		return types.StockLevel{
			BaseModel: types.BaseModel{ID: id, TenantID: "t1", CompanyID: "c1"},
			ProductID: "p1", WarehouseID: wh, QuantityOnHand: 5, QuantityAvailable: 5,
		}
	}
	mock := testutil.NewMockEntityRepository()
	seedStockLevels(t, mock, level("sl-reg", "w-reg"), level("sl-main", "w-main"))
	mock.Seed("Warehouse", map[string]any{"id": "w-main", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	mock.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "w-reg"})
	mock.Seed("Register", map[string]any{"id": "reg-2", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Register", map[string]any{"id": "reg-other", "tenant_id": "t1", "company_id": "c2", "warehouse_id": "w-reg"})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))

	cases := []struct {
		register, session, wantWarehouse string
	}{
		{"reg-1", "s1", "w-reg"},
		{"reg-2", "s2", "w-main"},
		{"", "s3", "w-main"},
	}
	for _, tc := range cases {
		resp, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
			ProductID: "p1", Quantity: 1, SessionID: tc.session, RegisterID: tc.register,
		})
		if err != nil {
			t.Fatalf("register %q: %v", tc.register, err)
		}
		if resp.WarehouseID != tc.wantWarehouse {
			t.Fatalf("register %q reserved in %q, want %q", tc.register, resp.WarehouseID, tc.wantWarehouse)
		}
	}
	if got := mockStockLevel(t, mock, "sl-main").QuantityReserved; got != 2 {
		t.Fatalf("main warehouse reserved = %v, want 2", got)
	}
	if _, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
		ProductID: "p1", Quantity: 1, SessionID: "s4", RegisterID: "reg-other",
	}); err == nil {
		t.Fatal("another company's register must not be used")
	}
}

// A sale decrement carrying the session as reservation reference consumes the
// session's own hold, so the cashier can sell the last reserved unit; another
// session's hold still blocks it.
func TestAtomicStockUpdate_SaleConsumesOwnSessionHold(t *testing.T) {
	setup := func() (Service, *testutil.MockEntityRepository, context.Context) {
		ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
		mock := testutil.NewMockEntityRepository()
		seedProduct(mock, "p1", false)
		mock.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
		mock.Seed("StockLevel", map[string]any{
			"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"quantity_on_hand": 3.0, "quantity_available": 0.0, "quantity_reserved": 3.0,
		})
		mock.Seed("StockReservation", map[string]any{
			"id": "hold-mine", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"quantity": 2.0, "status": "active", "reference_id": "sess-mine",
		})
		mock.Seed("StockReservation", map[string]any{
			"id": "hold-other", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"quantity": 1.0, "status": "active", "reference_id": "sess-other",
		})
		return NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{})), mock, ctx
	}
	sell := func(svc Service, ctx context.Context, qty float64, ref string) error {
		_, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{Items: []types.StockUpdateItem{{
			ProductID: "p1", WarehouseID: "w1", QuantityChange: -qty,
			MovementType: "sale", ReferenceID: "sale-1", ReservationRef: ref,
		}}})
		return err
	}

	svc, mock, ctx := setup()
	if err := sell(svc, ctx, 2, ""); err == nil {
		t.Fatal("without the session, reserved stock must block the sale")
	}
	if err := sell(svc, ctx, 2, "sess-mine"); err != nil {
		t.Fatalf("selling the session's own reserved units: %v", err)
	}
	levels, _, _ := crud.NewCRUDPort(mock).List(ctx, "StockLevel", map[string]any{"id": "sl-1"}, 1, 0)
	if len(levels) != 1 || conv.ToFloat64(levels[0]["quantity_on_hand"]) != 1 ||
		conv.ToFloat64(levels[0]["quantity_reserved"]) != 1 || conv.ToFloat64(levels[0]["quantity_available"]) != 0 {
		t.Fatalf("stock level after sale = %v", levels)
	}
	mine, _ := crud.NewCRUDPort(mock).Get(ctx, "StockReservation", "hold-mine")
	other, _ := crud.NewCRUDPort(mock).Get(ctx, "StockReservation", "hold-other")
	if conv.AsString(mine["status"]) != reservationStatusFulfilled || conv.AsString(other["status"]) != reservationStatusActive {
		t.Fatalf("holds after sale: mine=%v other=%v", mine["status"], other["status"])
	}

	// Selling more than the session holds consumes only its hold; the rest must
	// come from free stock, and the other session's unit is not free.
	svc, _, ctx = setup()
	if err := sell(svc, ctx, 3, "sess-mine"); err == nil {
		t.Fatal("another session's hold must still block the extra unit")
	}
}

// Two cart tabs of one session keep separate holds on the same product; a
// sale from one tab consumes its own hold first, then the session's other
// tab's hold, never another session's.
func TestReserveStock_CartTabsKeepSeparateHoldsAndSaleTakesOwnTabFirst(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedProduct(mock, "p1", false)
	mock.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	seedStockLevels(t, mock, testStockLevel("sl-1", 4))
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))

	reserve := func(tab string, qty float64) string {
		t.Helper()
		resp, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
			ProductID: "p1", WarehouseID: "w1", Quantity: qty, SessionID: "s1", CartTabID: tab,
		})
		if err != nil {
			t.Fatalf("reserve tab %s: %v", tab, err)
		}
		return resp.ReservationID
	}
	tab1 := reserve("1", 2)
	tab2 := reserve("2", 1)
	if tab1 == tab2 {
		t.Fatal("two tabs must not share one hold")
	}
	// Resizing tab 1 leaves tab 2's hold alone.
	if again := reserve("1", 1); again != tab1 {
		t.Fatalf("tab 1 resize created hold %s, want %s", again, tab1)
	}
	hold := func(id string) map[string]any {
		row, _ := crud.NewCRUDPort(mock).Get(ctx, "StockReservation", id)
		return row
	}
	if q := conv.ToFloat64(hold(tab2)["quantity"]); q != 1 {
		t.Fatalf("tab 2 hold = %v after resizing tab 1, want 1", q)
	}
	mock.Seed("StockReservation", map[string]any{
		"id": "hold-other", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity": 1.0, "status": "active", "reference_id": "s2#1",
	})
	lvl := mockStockLevel(t, mock, "sl-1")
	mock.Seed("StockLevel", map[string]any{
		"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 4.0, "quantity_available": 1.0, "quantity_reserved": lvl.QuantityReserved + 1,
	})

	// Tab 1 sells 3: its own unit, tab 2's unit and the one free unit; the
	// other session's hold is untouched.
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{Items: []types.StockUpdateItem{{
		ProductID: "p1", WarehouseID: "w1", QuantityChange: -3,
		MovementType: "sale", ReferenceID: "sale-1", ReservationRef: "s1#1",
	}}}); err != nil {
		t.Fatalf("sale from tab 1: %v", err)
	}
	for id, want := range map[string]string{tab1: reservationStatusFulfilled, tab2: reservationStatusFulfilled, "hold-other": reservationStatusActive} {
		if got := conv.AsString(hold(id)["status"]); got != want {
			t.Fatalf("hold %s status = %q, want %q", id, got, want)
		}
	}
}

// Weighed goods are held and sold in fractions. Growing a 0.7 hold to 0.8
// needs the 0.1 that is available, and selling 0.8 with 0.1 of it on hold
// leaves exactly zero: neither is refused over a float remainder.
func TestFractionalHoldGrowsAndSellsTheLastUnits(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	seedProduct(mock, "p1", false)
	mock.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "Main"})
	// The stock row and its hold as numeric(19,4) columns return them.
	seed := func(available, held float64) {
		mock.Seed("StockLevel", map[string]any{
			"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"quantity_on_hand": 0.8, "quantity_available": available, "quantity_reserved": held,
		})
		mock.Seed("StockReservation", map[string]any{
			"id": "hold-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
			"quantity": held, "status": "active", "reference_id": "s1", "expires_at": time.Now().Add(time.Hour),
		})
	}
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))

	seed(0.1, 0.7)
	if _, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
		ProductID: "p1", WarehouseID: "w1", Quantity: 0.8, SessionID: "s1",
	}); err != nil {
		t.Fatalf("growing the hold from 0.7 to 0.8 with 0.1 available: %v", err)
	}

	seed(0.7, 0.1)
	if _, err := svc.AtomicStockUpdate(ctx, types.AtomicStockUpdateRequest{Items: []types.StockUpdateItem{{
		ProductID: "p1", WarehouseID: "w1", QuantityChange: -0.8,
		MovementType: "sale", ReferenceID: "sale-1", ReservationRef: "s1",
	}}}); err != nil {
		t.Fatalf("selling the last 0.8 with 0.1 of it on hold: %v", err)
	}
	if lvl := mockStockLevel(t, mock, "sl-1"); math.Abs(lvl.QuantityOnHand) > 1e-9 || math.Abs(lvl.QuantityAvailable) > 1e-9 {
		t.Fatalf("after the sale on hand = %v, available = %v, want zero", lvl.QuantityOnHand, lvl.QuantityAvailable)
	}
}
