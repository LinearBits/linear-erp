package service

import (
	"context"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func seedInventorySetting(repo *testutil.MockEntityRepository, key string, value any) {
	repo.Seed("SystemSetting", map[string]any{
		"id": "inv-" + key, "tenant_id": "t1", "company_id": "c1",
		"category": "inventory", "setting_key": key, "setting_value": value,
	})
}

// A till hold without its own time lasts the company's till hold time: 15
// minutes until the company saves another.
func TestReserveStockHoldsForCompanyTillHoldTime(t *testing.T) {
	for _, tc := range []struct {
		name  string
		saved any
		want  time.Duration
	}{
		{name: "default", want: 15 * time.Minute},
		{name: "saved", saved: "45", want: 45 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
			mock := testutil.NewMockEntityRepository()
			seedStockLevels(t, mock, testStockLevel("sl-1", 10))
			if tc.saved != nil {
				seedInventorySetting(mock, "reservation_minutes", tc.saved)
			}
			svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{}))
			before := time.Now()
			resp, err := svc.ReserveStock(ctx, types.ReserveStockRequest{
				ProductID: "p1", WarehouseID: "w1", Quantity: 1, ReservationID: "cart-1",
			})
			if err != nil {
				t.Fatal(err)
			}
			row, err := mock.Get(ctx, "StockReservation", resp.ReservationID)
			if err != nil {
				t.Fatal(err)
			}
			expires := conv.ToTime(row["expires_at"])
			if got := expires.Sub(before); got < tc.want-time.Minute || got > tc.want+time.Minute {
				t.Fatalf("hold lasts %v, want about %v", got, tc.want)
			}
		})
	}
}

// The company's adjustment approval limit replaces a stock clerk's built-in
// one; a role without a limit keeps none.
func TestAdjustStock_CompanyApprovalLimit(t *testing.T) {
	clerk := adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 100}}
	svc, repo, _ := adjustmentTestService(t, clerk)
	seedInventorySetting(repo, "adjustment_approval_qty", "5")
	out, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-8", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "write_off", Quantity: 8,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != stockAdjustmentPendingApproval {
		t.Fatalf("8 above the company limit of 5: status %q, want pending_approval", out.Status)
	}

	owner := adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}}
	svc, repo, _ = adjustmentTestService(t, owner)
	seedInventorySetting(repo, "adjustment_approval_qty", "5")
	out, err = svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-8b", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "write_off", Quantity: 8,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != stockAdjustmentPosted {
		t.Fatalf("a role without a limit: status %q, want posted", out.Status)
	}
}

// A product without its own low-stock level takes the company's.
func TestGetStockLevelTakesCompanyLowStockLevel(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1"})
	mock.Seed("Product", map[string]any{"id": "p2", "tenant_id": "t1", "company_id": "c1", "reorder_level": 9.0})
	deps := inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{})
	deps.Registry.Register(plugincaps.CapCatalogLookup, plugincaps.NewCRUDCatalogLookup(deps.CRUD))
	svc := NewService(deps)
	if got := svc.ProductReorderPoint(ctx, "p1"); got != 0 {
		t.Fatalf("no company level: reorder point %v, want 0", got)
	}
	seedInventorySetting(mock, "low_stock_threshold", "4")
	if got := svc.ProductReorderPoint(ctx, "p1"); got != 4 {
		t.Fatalf("company level 4: reorder point %v", got)
	}
	if got := svc.ProductReorderPoint(ctx, "p2"); got != 9 {
		t.Fatalf("a product's own level wins: reorder point %v, want 9", got)
	}
}

// counterAuthPort is a stock clerk: everything but approving stock counts.
type counterAuthPort struct{ permissiveInventoryAuthPort }

func (counterAuthPort) CheckPermission(_ context.Context, resource, action string) error {
	if resource == "stockcount" && action == plugincaps.ActionApprove {
		return apperr.Forbidden("no approve")
	}
	return nil
}

// With blind counts on, a counter reads count lines without their expected
// quantity and variance; an approver still sees them; off, everyone does.
func TestStockCountLinesAreBlindForCounters(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("StockCountItem", map[string]any{
		"id": "line-1", "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-1",
		"product_id": "p1", "counted_quantity": 7.0, "expected_quantity": 10.0, "variance": -3.0,
	})
	read := func(auth plugincaps.AuthorizationPort) map[string]any {
		svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{})).(*DefaultService)
		svc.auth = auth
		rows, _, err := svc.StockCountItems().List(ctx, map[string]any{"stock_count_id": "sc-1"}, 10, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("rows = %v, err = %v", rows, err)
		}
		return rows[0]
	}
	if row := read(counterAuthPort{}); row["expected_quantity"] == nil {
		t.Fatalf("blind counts off: counter row = %v, want the expected quantity", row)
	}
	seedInventorySetting(mock, "blind_counts", "true")
	if row := read(counterAuthPort{}); row["expected_quantity"] != nil || row["variance"] != nil || row["counted_quantity"] != 7.0 {
		t.Fatalf("blind counts on: counter row = %v, want no expected quantity or variance", row)
	}
	if row := read(permissiveInventoryAuthPort{}); row["expected_quantity"] != 10.0 {
		t.Fatalf("blind counts on: approver row = %v, want the expected quantity", row)
	}
}

// settingsReadFails is a CRUD port whose company settings cannot be read.
type settingsReadFails struct{ plugincaps.CRUDPort }

func (s settingsReadFails) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if entity == "SystemSetting" {
		return nil, 0, apperr.Internal("settings unavailable", nil)
	}
	return s.CRUDPort.List(ctx, entity, filters, limit, offset)
}

// Settings that cannot be read keep a count blind for a counter (an
// approver still sees the expected quantities).
func TestStockCountLinesStayBlindWhenSettingsCannotBeRead(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("StockCountItem", map[string]any{
		"id": "line-1", "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-1",
		"product_id": "p1", "counted_quantity": 7.0, "expected_quantity": 10.0, "variance": -3.0,
	})
	read := func(auth plugincaps.AuthorizationPort) map[string]any {
		svc := NewService(inventoryTestDepsWith(settingsReadFails{crud.NewCRUDPort(mock)}, events.NewBus(), &stubInventoryTxManager{})).(*DefaultService)
		svc.auth = auth
		rows, _, err := svc.StockCountItems().List(ctx, map[string]any{"stock_count_id": "sc-1"}, 10, 0)
		if err != nil || len(rows) != 1 {
			t.Fatalf("rows = %v, err = %v", rows, err)
		}
		return rows[0]
	}
	if row := read(counterAuthPort{}); row["expected_quantity"] != nil || row["variance"] != nil {
		t.Fatalf("unreadable settings: counter row = %v, want no expected quantity or variance", row)
	}
	if row := read(permissiveInventoryAuthPort{}); row["expected_quantity"] != 10.0 {
		t.Fatalf("unreadable settings: approver row = %v, want the expected quantity", row)
	}
}

// The hub's stock value is cost data: who may not view inventory reports
// (a cashier with the stock view) gets the counts without it.
func TestHubStatsHideTheStockValueFromWhoCannotViewReports(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(testutil.NewMockEntityRepository()), events.NewBus(), &stubInventoryTxManager{})).(*DefaultService)
	stats := &types.GetInventoryHubStatsResponse{TotalProducts: 3, TotalValue: 1250}

	svc.auth = permissiveInventoryAuthPort{}
	if got := svc.hubStatsFor(ctx, stats); got.TotalValue != 1250 || got.ValuationIncomplete {
		t.Fatalf("report viewer sees %+v, want the value", got)
	}
	svc.auth = noReportsAuthPort{}
	got := svc.hubStatsFor(ctx, stats)
	if got.TotalValue != 0 || !got.ValuationIncomplete || got.TotalProducts != 3 {
		t.Fatalf("cashier sees %+v, want the counts without the value", got)
	}
	if stats.TotalValue != 1250 {
		t.Fatal("hiding the value changed the shared (cached) stats")
	}
}

type noReportsAuthPort struct{ permissiveInventoryAuthPort }

func (noReportsAuthPort) CheckPermission(_ context.Context, resource, _ string) error {
	if resource == "inventory_reports" {
		return apperr.Forbidden("no reports")
	}
	return nil
}

// With blind counts on, the count sheet a counter loads holds the lines
// without their book quantities, and says it is blind; an approver's has them.
func TestWarehouseStockIsBlindForCounters(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	mock := testutil.NewMockEntityRepository()
	mock.Seed("StockLevel", map[string]any{
		"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 10.0, "quantity_available": 8.0, "quantity_reserved": 2.0,
	})
	read := func(auth plugincaps.AuthorizationPort) *types.GetWarehouseStockResponse {
		svc := NewService(inventoryTestDepsWith(crud.NewCRUDPort(mock), events.NewBus(), &stubInventoryTxManager{})).(*DefaultService)
		svc.auth = auth
		res, err := svc.GetWarehouseStock(ctx, types.GetWarehouseStockRequest{WarehouseID: "w1"})
		if err != nil || len(res.Items) != 1 {
			t.Fatalf("res = %+v, err = %v", res, err)
		}
		return res
	}
	if res := read(counterAuthPort{}); res.Blind || res.Items[0].QuantityOnHand != 10 {
		t.Fatalf("blind counts off: counter sheet = %+v, want the quantities", res)
	}
	seedInventorySetting(mock, "blind_counts", "true")
	if res := read(counterAuthPort{}); !res.Blind || res.Items[0].QuantityOnHand != 0 || res.Items[0].QuantityAvailable != 0 || res.Items[0].ProductID != "p1" {
		t.Fatalf("blind counts on: counter sheet = %+v, want the lines without quantities", res)
	}
	if res := read(permissiveInventoryAuthPort{}); res.Blind || res.Items[0].QuantityOnHand != 10 {
		t.Fatalf("blind counts on: approver sheet = %+v, want the quantities", res)
	}
}
