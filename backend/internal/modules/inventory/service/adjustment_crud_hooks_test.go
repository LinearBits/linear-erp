package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestAdjustmentTypeSign(t *testing.T) {
	for typ, want := range map[string]float64{"opening": 1, "add": 1, "found": 1, "remove": -1, "damaged": -1, "write_off": -1} {
		if got, ok := adjustmentTypeSign(typ); !ok || got != want {
			t.Fatalf("%s: got %v/%v, want %v", typ, got, ok, want)
		}
	}
	for _, typ := range []string{"mystery", "decrease", "subtract", "damage", "Add"} {
		if _, ok := adjustmentTypeSign(typ); ok {
			t.Fatalf("%s: synonyms and unknown adjustment types must be refused", typ)
		}
	}
	if _, ok := adjustmentTypeSign("mystery"); ok {
		t.Fatal("unknown adjustment types must be rejected, not treated as increases")
	}
}

// adjustmentAuthPort gives the caller callerLimits and resolves other users'
// limits from byUser.
type adjustmentAuthPort struct {
	permissiveInventoryAuthPort
	callerLimits plugincaps.RoleLimits
	byUser       map[string]plugincaps.RoleLimits
}

func (p adjustmentAuthPort) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return p.callerLimits, nil
}

func (p adjustmentAuthPort) RoleLimitsForUser(_ context.Context, req plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return p.byUser[req.UserID], nil
}

func adjustmentTestService(t *testing.T, auth adjustmentAuthPort) (*DefaultService, *testutil.MockEntityRepository, *recordingLandedCostFinance) {
	t.Helper()
	repo := companyRepo()
	repo.Seed("Warehouse", map[string]any{"id": "w1", "tenant_id": "t1", "company_id": "c1", "name": "w1"})
	repo.Seed("Product", map[string]any{"id": "p1", "tenant_id": "t1", "company_id": "c1", "cost_price": 2.5})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-1", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "warehouse_id": "w1",
		"quantity_on_hand": 50.0, "quantity_available": 50.0,
	})
	crudPort := crud.NewCRUDPort(repo)
	reg := pluginkit.NewServiceRegistry()
	reg.Register(plugincaps.CapAuthorization, auth)
	reg.Register(plugincaps.CapCatalogProductSnapshot, testCatalogProductSnapshot{repo: crudPort})
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: reg, TxMgr: &stubInventoryTxManager{}, EventBus: events.NewBus()})).(*DefaultService)
	fin := &recordingLandedCostFinance{}
	svc.finance = fin
	issued := 0
	svc.adjustmentNumber = func(context.Context, string, string) (string, error) {
		issued++
		return fmt.Sprintf("ADJ-%06d", issued), nil
	}
	return svc, repo, fin
}

func adjustmentCtx(userID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: "cashier"})
}

// A write-off moves the stock and books its value at average cost: Dr the
// inventory adjustment expense, Cr the product's inventory account, once.
func TestAdjustStock_WriteOffPostsJournalAtAverageCost(t *testing.T) {
	svc, repo, fin := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	out, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-1", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "write_off", Quantity: 4, Reason: "broken",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.ApprovedBy != "u1" {
		t.Fatalf("approved_by = %q, want the requester within their limit", out.ApprovedBy)
	}
	if got := onHand(t, repo, "sl-1"); got != 46 {
		t.Fatalf("on hand = %v, want 46", got)
	}
	if len(fin.entries) != 1 {
		t.Fatalf("journals = %d, want 1", len(fin.entries))
	}
	entry := fin.entries[0]
	if entry.DedupeKey != "stock-adjustment:adj-1" {
		t.Fatalf("dedupe key = %q", entry.DedupeKey)
	}
	want := map[string][2]float64{
		plugincaps.InventoryAccount: {0, 10},
		inventoryAdjustmentAccount:  {10, 0},
	}
	if len(entry.Lines) != len(want) {
		t.Fatalf("lines = %+v", entry.Lines)
	}
	for _, l := range entry.Lines {
		if w, ok := want[l.AccountID]; !ok || w[0] != l.Debit || w[1] != l.Credit {
			t.Fatalf("line %+v, want %v", l, want)
		}
	}
	row, err := repo.Get(context.Background(), "StockAdjustment", "adj-1")
	if err != nil || row == nil {
		t.Fatalf("adjustment row: %v %v", row, err)
	}
	if row["adjustment_number"] != "ADJ-000001" {
		t.Fatalf("adjustment_number = %v, want the company's next ADJ number", row["adjustment_number"])
	}
	if _, err := svc.Adjustments().Update(adjustmentCtx("u1"), "adj-1", map[string]any{"quantity": 40.0}); !apperr.IsBadRequest(err) {
		t.Fatalf("changing a posted adjustment's quantity: want validation error, got %v", err)
	}
	if _, err := svc.Adjustments().Update(adjustmentCtx("u1"), "adj-1", map[string]any{"adjustment_number": "ADJ-OTHER"}); !apperr.IsBadRequest(err) {
		t.Fatalf("changing a posted adjustment's number: want validation error, got %v", err)
	}
	if _, err := svc.Adjustments().Update(adjustmentCtx("u1"), "adj-1", map[string]any{"notes": "shelf recount"}); err != nil {
		t.Fatalf("notes on a posted adjustment: %v", err)
	}
	if _, err := svc.Adjustments().Archive(adjustmentCtx("u1"), "adj-1"); err == nil {
		t.Fatal("archiving a posted adjustment must be refused")
	}
	if err := svc.Adjustments().Delete(adjustmentCtx("u1"), "adj-1"); !apperr.IsBadRequest(err) {
		t.Fatalf("deleting a posted adjustment: want validation error, got %v", err)
	}
}

// Opening stock is booked Dr the product's inventory account / Cr opening
// balance equity, and only before its first movement in the warehouse.
func TestAdjustStock_OpeningStockCreditsOpeningBalanceEquity(t *testing.T) {
	svc, repo, fin := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	if _, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-open", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "opening", Quantity: 10,
	}); err != nil {
		t.Fatal(err)
	}
	if got := onHand(t, repo, "sl-1"); got != 60 {
		t.Fatalf("on hand = %v, want 60", got)
	}
	if len(fin.entries) != 1 {
		t.Fatalf("journals = %d, want 1", len(fin.entries))
	}
	want := map[string][2]float64{
		plugincaps.InventoryAccount:            {25, 0},
		plugincaps.OpeningBalanceEquityAccount: {0, 25},
	}
	if len(fin.entries[0].Lines) != len(want) {
		t.Fatalf("lines = %+v", fin.entries[0].Lines)
	}
	for _, l := range fin.entries[0].Lines {
		if w, ok := want[l.AccountID]; !ok || w[0] != l.Debit || w[1] != l.Credit {
			t.Fatalf("line %+v, want %v", l, want)
		}
	}
	_, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-open-2", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "opening", Quantity: 1,
	})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("second opening stock: want validation error, got %v", err)
	}
}

// Stock found is the opposite entry: Dr inventory, Cr the adjustment account.
func TestAdjustmentJournalLines_NetsGainsAndLosses(t *testing.T) {
	accounts := map[string]string{"raw": plugincaps.RawMaterialsInventoryAccount}
	lines := adjustmentJournalLines([]types.StockUpdateItem{
		{ProductID: "raw", QuantityChange: 3, UnitCost: 2},
		{ProductID: "p", QuantityChange: -1, UnitCost: 1.5},
	}, accounts, inventoryAdjustmentAccount, "count", 2)
	want := map[string][2]float64{
		plugincaps.RawMaterialsInventoryAccount: {6, 0},
		plugincaps.InventoryAccount:             {0, 1.5},
		inventoryAdjustmentAccount:              {0, 4.5},
	}
	if len(lines) != len(want) {
		t.Fatalf("lines = %+v", lines)
	}
	for _, l := range lines {
		if w, ok := want[l.AccountID]; !ok || w[0] != l.Debit || w[1] != l.Credit {
			t.Fatalf("line %+v, want %v", l, want)
		}
	}
}

// Above the requester's limit an adjustment moves nothing: it waits as
// pending_approval with an approval request; approving the request posts it
// (stock and journal, approver recorded), rejecting it cancels it with the
// reason.
func TestAdjustStock_OverLimitWaitsForApprovalRequest(t *testing.T) {
	auth := adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 5}}
	svc, repo, fin := adjustmentTestService(t, auth)
	req := types.AdjustStockRequest{ID: "adj-big", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "write_off", Quantity: 8}

	out, err := svc.AdjustStock(adjustmentCtx("u1"), req)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != stockAdjustmentPendingApproval || out.ApprovedBy != "" {
		t.Fatalf("over limit: status %q approved_by %q, want pending_approval and no approver", out.Status, out.ApprovedBy)
	}
	if got := onHand(t, repo, "sl-1"); got != 50 || len(fin.entries) != 0 {
		t.Fatalf("a pending adjustment moved stock (%v) or posted (%d)", got, len(fin.entries))
	}
	requests, _, err := repo.List(context.Background(), "ApprovalWorkflow", map[string]any{"entity_id": "adj-big"}, 10, 0)
	if err != nil || len(requests) != 1 || requests[0]["entity_type"] != "stock_adjustment" || requests[0]["status"] != "pending" {
		t.Fatalf("approval requests = %v (%v), want one pending stock_adjustment request", requests, err)
	}

	approverCtx := adjustmentCtx("mgr")
	if err := svc.applyStockAdjustmentOutcome(approverCtx, "adj-big", "approved", ""); err != nil {
		t.Fatal(err)
	}
	row, _ := repo.Get(context.Background(), "StockAdjustment", "adj-big")
	if row["status"] != stockAdjustmentPosted || row["approved_by"] != "mgr" {
		t.Fatalf("approved adjustment = %v, want posted by mgr", row)
	}
	if got := onHand(t, repo, "sl-1"); got != 42 || len(fin.entries) != 1 {
		t.Fatalf("approved adjustment: on hand %v (want 42), journals %d (want 1)", got, len(fin.entries))
	}
	if err := svc.applyStockAdjustmentOutcome(approverCtx, "adj-big", "approved", ""); !apperr.IsConflict(err) {
		t.Fatalf("deciding a posted adjustment again: want conflict, got %v", err)
	}

	req.ID = "adj-big-2"
	if _, err := svc.AdjustStock(adjustmentCtx("u1"), req); err != nil {
		t.Fatal(err)
	}
	if err := svc.applyStockAdjustmentOutcome(approverCtx, "adj-big-2", "rejected", "count again"); err != nil {
		t.Fatal(err)
	}
	row, _ = repo.Get(context.Background(), "StockAdjustment", "adj-big-2")
	if row["status"] != stockAdjustmentCancelled || row["notes"] != "Rejected: count again" {
		t.Fatalf("rejected adjustment = %v, want cancelled with the reason", row)
	}
	if got := onHand(t, repo, "sl-1"); got != 42 || len(fin.entries) != 1 {
		t.Fatalf("a rejected adjustment moved stock (%v) or posted (%d)", got, len(fin.entries))
	}
}

func TestAdjustStock_RefusesOutOfScaleQuantityBeforeApproval(t *testing.T) {
	auth := adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 5}}
	svc, repo, _ := adjustmentTestService(t, auth)
	ctx := adjustmentCtx("u1")
	_, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
		ID: "adj-precision", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "write_off", Quantity: 5.00001,
	})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("adjustment: %v, want validation before routing approval", err)
	}
	if approvals, _, err := repo.List(ctx, "ApprovalWorkflow", map[string]any{"entity_id": "adj-precision"}, 1, 0); err != nil || len(approvals) != 0 {
		t.Fatalf("invalid quantity created approval: %v, %v", approvals, err)
	}
}

func TestAdjustStock_ApprovalRetainsOpeningUnitCost(t *testing.T) {
	auth := adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 5}}
	svc, repo, fin := adjustmentTestService(t, auth)
	rate := 1.125
	result, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-opening-cost", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "opening", Quantity: 8, UnitCost: &rate,
	})
	if err != nil || result.Status != stockAdjustmentPendingApproval || len(fin.entries) != 0 {
		t.Fatalf("submit opening = %v, %v; journals %v", result, err, fin.entries)
	}
	if err := svc.applyStockAdjustmentOutcome(adjustmentCtx("mgr"), result.ID, "approved", ""); err != nil {
		t.Fatal(err)
	}
	if got := onHand(t, repo, "sl-1"); got != 58 || len(fin.entries) != 1 {
		t.Fatalf("approved stock = %v, journals = %v", got, fin.entries)
	}
	for _, line := range fin.entries[0].Lines {
		if line.Debit+line.Credit != 9 {
			t.Fatalf("approval lost the opening rate: %+v", line)
		}
	}
}

func TestAdjustStock_ApprovalRechecksOpeningStockHistory(t *testing.T) {
	auth := adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 5}}
	svc, repo, fin := adjustmentTestService(t, auth)
	ctx := adjustmentCtx("u1")
	opening, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
		ID: "adj-opening", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "opening", Quantity: 8,
	})
	if err != nil || opening.Status != stockAdjustmentPendingApproval {
		t.Fatalf("opening = %v, %v, want pending approval", opening, err)
	}
	if _, err := svc.AdjustStock(ctx, types.AdjustStockRequest{
		ID: "adj-later", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "add", Quantity: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.applyStockAdjustmentOutcome(adjustmentCtx("mgr"), "adj-opening", "approved", ""); !apperr.IsBadRequest(err) {
		t.Fatalf("opening approval after a stock movement: %v, want validation", err)
	}
	if got := onHand(t, repo, "sl-1"); got != 51 || len(fin.entries) != 1 {
		t.Fatalf("refused opening changed stock or the ledger: on hand %v, journals %d", got, len(fin.entries))
	}
}

// A product that does not track inventory has no stock: an adjustment of it
// is refused instead of recording a document and booking a value for stock
// that never moved.
func TestAdjustStock_RefusesProductThatDoesNotTrackInventory(t *testing.T) {
	svc, repo, fin := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	repo.Seed("Product", map[string]any{
		"id": "delivery", "tenant_id": "t1", "company_id": "c1", "cost_price": 30.0, "track_inventory": false,
	})
	_, err := svc.AdjustStock(adjustmentCtx("u1"), types.AdjustStockRequest{
		ID: "adj-service", ProductID: "delivery", WarehouseID: "w1", AdjustmentType: "add", Quantity: 2,
	})
	if !apperr.IsBadRequest(err) {
		t.Fatalf("adjusting an untracked product: want validation error, got %v", err)
	}
	if len(fin.entries) != 0 {
		t.Fatalf("an adjustment that moved no stock posted %d journal(s)", len(fin.entries))
	}
	if row, _ := repo.Get(context.Background(), "StockAdjustment", "adj-service"); row != nil {
		t.Fatalf("an adjustment that moved no stock was recorded: %v", row)
	}
}

// The adjust page sends the same id until an attempt succeeds, so a save whose
// response was lost is retried: the retry answers with the recorded
// adjustment instead of failing on it, and moves and books nothing again.
func TestAdjustStock_RetryAnswersWithTheRecordedAdjustment(t *testing.T) {
	svc, repo, fin := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	req := types.AdjustStockRequest{ID: "adj-retry", ProductID: "p1", WarehouseID: "w1", AdjustmentType: "write_off", Quantity: 4}
	first, err := svc.AdjustStock(adjustmentCtx("u1"), req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.AdjustStock(adjustmentCtx("u1"), req)
	if err != nil {
		t.Fatalf("retry of a posted adjustment: %v", err)
	}
	if again.ID != first.ID || again.Status != first.Status || again.ApprovedBy != first.ApprovedBy {
		t.Fatalf("retry = %+v, want the recorded %+v", again, first)
	}
	if got := onHand(t, repo, "sl-1"); got != 46 {
		t.Fatalf("on hand = %v, want 46 (moved once)", got)
	}
	if len(fin.entries) != 1 {
		t.Fatalf("journals = %d, want 1", len(fin.entries))
	}
}
