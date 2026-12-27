package service

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

func TestCreateStockCount_RejectsNonDraftStatus(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	registerInventoryTestCapabilities(reg, crud.NewCRUDPort(companyRepo()))
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{Registry: reg}))
	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "tenant_admin",
	})
	_, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "wh-1",
		Status:      "approved",
		TenantID:    "t1",
		CompanyID:   "c1",
	})
	if err == nil {
		t.Fatal("expected non-draft create status to fail")
	}
}

func TestCreateStockCount_RejectsTenantScopeMismatch(t *testing.T) {
	reg := pluginkit.NewServiceRegistry()
	registerInventoryTestCapabilities(reg, crud.NewCRUDPort(companyRepo()))
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{Registry: reg}))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID:  "t1",
		CompanyID: "c1",
		UserID:    "u1",
		Role:      "tenant_admin",
	})
	_, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "wh-1",
		TenantID:    "t-other",
		CompanyID:   "c1",
	})
	if err == nil {
		t.Fatal("expected tenant scope mismatch error")
	}
}

func TestCreateStockCountRejectsMalformedCountedQuantity(t *testing.T) {
	svc, _, ctx := transferTestService(t)
	for _, counted := range []any{"unknown", math.NaN(), math.Inf(1)} {
		if _, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
			WarehouseID: "w-src", Items: []map[string]any{{"product_id": "p1", "counted_quantity": counted}},
		}); err == nil {
			t.Errorf("accepted malformed counted quantity %v", counted)
		}
	}
}

func TestCreateCompletedStockCountRejectsIncompleteLines(t *testing.T) {
	svc, _, ctx := transferTestService(t)
	for _, item := range []map[string]any{
		{"product_id": "p1"},
		{"counted_quantity": 1.0},
		{},
	} {
		if _, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
			WarehouseID: "w-src", Status: "completed", Items: []map[string]any{item},
		}); err == nil {
			t.Errorf("completed count accepted an incomplete line: %v", item)
		}
	}
}

func TestCreateStockCountRejectsDuplicateProductAndVariant(t *testing.T) {
	svc, _, ctx := transferTestService(t)
	_, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src", Status: "completed", Items: []map[string]any{
			{"product_id": "p1", "counted_quantity": 7.0},
			{"product_id": "p1", "counted_quantity": 8.0},
		},
	})
	if err == nil {
		t.Fatal("accepted duplicate product and variant lines")
	}
}

func TestStockCountGenericUpdateCannotMoveWarehouseOrApprove(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	out, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src", Status: "completed", Items: []map[string]any{{"product_id": "p1", "counted_quantity": 7.0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, patch := range []map[string]any{{"warehouse_id": "w-dst"}, {"status": "approved"}, {"status": "unknown"}} {
		if _, err := svc.StockCounts().Update(ctx, out.StockCountID, patch); err == nil {
			t.Errorf("generic update accepted %v", patch)
		}
	}
	row, err := repo.Get(ctx, "StockCount", out.StockCountID)
	if err != nil || row["warehouse_id"] != "w-src" || row["status"] != "completed" {
		t.Fatalf("generic update changed count header: %v, err=%v", row, err)
	}
}

// A count is recorded complete: there is no draft to come back to (its lines
// are written once), a generic write may still add notes, and the status
// moves only through approve and cancel.
func TestStockCountIsRecordedCompleteAndKeepsNotesEdits(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	if _, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src", Status: "draft", Items: []map[string]any{{"product_id": "p1", "counted_quantity": 7.0}},
	}); !apperr.IsBadRequest(err) {
		t.Fatalf("draft count = %v, want validation error", err)
	}
	out, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src", Items: []map[string]any{{"product_id": "p1", "counted_quantity": 7.0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StockCounts().Update(ctx, out.StockCountID, map[string]any{"status": "", "notes": "counted"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StockCounts().Update(ctx, out.StockCountID, map[string]any{"status": "draft"}); err == nil {
		t.Fatal("a recorded count was reopened by a generic write")
	}
	row, err := repo.Get(ctx, "StockCount", out.StockCountID)
	if err != nil || row["status"] != "completed" || row["notes"] != "counted" {
		t.Fatalf("recorded count = %v, err=%v", row, err)
	}
}

func TestApproveStockCountRejectsMalformedStoredQuantity(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	repo.Seed("StockCount", map[string]any{
		"id": "sc-invalid", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "w-src", "status": "completed",
	})
	repo.Seed("StockCountItem", map[string]any{
		"id": "line-invalid", "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-invalid",
		"product_id": "p1", "counted_quantity": "unknown", "expected_quantity": 10.0,
	})
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-invalid"}); err == nil {
		t.Fatal("approved a count with a malformed stored quantity")
	}
	row, err := repo.Get(ctx, "StockCount", "sc-invalid")
	if err != nil || row["status"] != "completed" || onHand(t, repo, "sl-src") != 10 {
		t.Fatalf("invalid approval changed count or stock: row=%v err=%v", row, err)
	}
}

func TestApproveStockCountRejectsDuplicateStoredLines(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	repo.Seed("StockCount", map[string]any{
		"id": "sc-duplicate", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "w-src", "status": "completed",
	})
	for _, line := range []struct {
		id      string
		counted float64
	}{
		{"line-one", 7},
		{"line-two", 8},
	} {
		repo.Seed("StockCountItem", map[string]any{
			"id": line.id, "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-duplicate",
			"product_id": "p1", "counted_quantity": line.counted, "expected_quantity": 10.0,
		})
	}
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-duplicate"}); err == nil {
		t.Fatal("approved duplicate product and variant lines")
	}
	row, err := repo.Get(ctx, "StockCount", "sc-duplicate")
	if err != nil || row["status"] != "completed" || onHand(t, repo, "sl-src") != 10 {
		t.Fatalf("duplicate approval changed count or stock: row=%v err=%v", row, err)
	}
}

func TestApproveStockCount_BindsApprovedByAndScopesCompany(t *testing.T) {
	repo := companyRepo()
	repo.Seed("StockCount", map[string]any{
		"id": "sc-own", "tenant_id": "t1", "company_id": "c1",
		"warehouse_id": "wh-1", "status": "completed",
	})
	repo.Seed("StockCount", map[string]any{
		"id": "sc-other", "tenant_id": "t1", "company_id": "c2",
		"warehouse_id": "wh-2", "status": "completed",
	})
	reg := pluginkit.NewServiceRegistry()
	registerInventoryTestCapabilities(reg, crud.NewCRUDPort(repo))
	svc := NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo),
		Registry: reg,
		TxMgr:    testutil.NoOpTxManager{},
	}))

	ctx := tenant.WithScope(context.Background(), tenant.Scope{
		TenantID: "t1", CompanyID: "c1", UserID: "approver-1", Role: "manager",
	})

	_, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{
		StockCountID: "sc-other",
	})
	if err == nil {
		t.Fatal("expected cross-company approve to fail")
	}

	out, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{
		StockCountID: "sc-own",
	})
	if err != nil {
		t.Fatalf("ApproveStockCount: %v", err)
	}
	if out.ApprovedBy != "approver-1" {
		t.Fatalf("ApprovedBy = %q, want authenticated user", out.ApprovedBy)
	}
	row, err := repo.Get(ctx, "StockCount", "sc-own")
	if err != nil {
		t.Fatal(err)
	}
	if row["approved_by"] != "approver-1" {
		t.Fatalf("persisted approved_by = %v, want approver-1", row["approved_by"])
	}
	if row["status"] != "approved" {
		t.Fatalf("status = %v, want approved", row["status"])
	}
}

func TestCancelStockCount_AbandonsUnapprovedCount(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	out, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src",
		Status:      "completed",
		Items:       []map[string]any{{"product_id": "p1", "counted_quantity": 7.0}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	cancelled, err := svc.CancelStockCount(ctx, types.CancelStockCountRequest{StockCountID: out.StockCountID})
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if cancelled.Status != "cancelled" {
		t.Fatalf("status = %s", cancelled.Status)
	}
	if got := onHand(t, repo, "sl-src"); got != 10 {
		t.Fatalf("on-hand after cancel = %v, want 10", got)
	}
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: out.StockCountID}); err == nil {
		t.Fatal("a cancelled count must not be approved")
	}
	if _, err := svc.CancelStockCount(ctx, types.CancelStockCountRequest{StockCountID: out.StockCountID}); err == nil {
		t.Fatal("a cancelled count must not be cancelled again")
	}
}

func TestStockCountApprovableStatus(t *testing.T) {
	// Only a finished count (all lines counted) is applied.
	if !stockCountApprovableStatus("completed") {
		t.Fatal("completed should be approvable")
	}
	for _, status := range []string{"draft", "in_progress", "approved", "cancelled", ""} {
		if stockCountApprovableStatus(status) {
			t.Fatalf("%s should not be approvable", status)
		}
	}
}

// The count freezes the warehouse's on-hand as the expected quantity (the
// client's copy is ignored) and approval applies counted − expected once.
func TestStockCount_CreateThenApproveAppliesVariance(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	out, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src",
		Status:      "completed",
		CountedAt:   "2026-09-25",
		Items: []map[string]any{
			{"product_id": "p1", "system_quantity": 0.0, "counted_quantity": 7.0},
		},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	items, _, err := repo.List(ctx, "StockCountItem", map[string]any{"stock_count_id": out.StockCountID}, 10, 0)
	if err != nil || len(items) != 1 {
		t.Fatalf("count items = %v, %v", items, err)
	}
	if got := items[0]["expected_quantity"]; got != 10.0 {
		t.Fatalf("expected_quantity = %v, want 10 (warehouse on-hand)", got)
	}
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: out.StockCountID}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if got := onHand(t, repo, "sl-src"); got != 7 {
		t.Fatalf("on-hand after approval = %v, want 7", got)
	}
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: out.StockCountID}); err == nil {
		t.Fatal("an approved count must not be approved again")
	}
	if got := onHand(t, repo, "sl-src"); got != 7 {
		t.Fatalf("on-hand after second approval = %v, want 7", got)
	}
}

type limitedInventoryAuthPort struct {
	permissiveInventoryAuthPort
	limits plugincaps.RoleLimits
}

func (p limitedInventoryAuthPort) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return p.limits, nil
}

// Approving posts adjustments, so a role that may not adjust stock (a
// cashier) cannot approve, and MaxStockAdjustment applies to each variance.
func TestApproveStockCount_EnforcesAdjustmentLimits(t *testing.T) {
	newSvc := func(limits plugincaps.RoleLimits) (Service, *testutil.MockEntityRepository) {
		repo := companyRepo()
		repo.Seed("StockCount", map[string]any{
			"id": "sc-1", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "wh-1", "status": "completed",
		})
		repo.Seed("StockCountItem", map[string]any{
			"id": "sci-1", "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-1",
			"product_id": "p1", "expected_quantity": 0.0, "counted_quantity": 10.5, "variance": 10.5,
		})
		reg := pluginkit.NewServiceRegistry()
		reg.Register(plugincaps.CapAuthorization, limitedInventoryAuthPort{limits: limits})
		crudPort := crud.NewCRUDPort(repo)
		reg.Register(plugincaps.CapCatalogProductSnapshot, testCatalogProductSnapshot{repo: crudPort})
		return NewService(depstest.Complete(pluginkit.ServiceDeps{CRUD: crudPort, Registry: reg, TxMgr: testutil.NoOpTxManager{}})), repo
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})

	svc, _ := newSvc(plugincaps.RoleLimits{CanAdjustStock: false})
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-1"}); !apperr.IsForbidden(err) {
		t.Fatalf("cashier approve: want forbidden, got %v", err)
	}
	svc, _ = newSvc(plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 10})
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-1"}); !apperr.IsForbidden(err) {
		t.Fatalf("variance 10.5 over limit 10: want forbidden, got %v", err)
	}
}

// totalOnRequestRepo counts a list's rows only when the filters ask for it,
// as the Postgres repository does.
type totalOnRequestRepo struct {
	*testutil.MockEntityRepository
}

func (r *totalOnRequestRepo) List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	wanted, _ := filters["include_total"].(bool)
	rows, total, err := r.MockEntityRepository.List(ctx, entity, filters, limit, offset)
	if !wanted {
		total = 0
	}
	return rows, total, err
}

// A product with sizes or colours holds stock per variant: each row names its
// variant, or a count could not tell the rows of one product apart. The total
// tells the client how many rows the warehouse has beyond the page.
func TestGetWarehouseStock_NamesTheVariantOfEachRowAndTotalsTheWarehouse(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	mock := testutil.NewMockEntityRepository()
	level := func(id, variantID string, qty float64) types.StockLevel {
		return types.StockLevel{
			BaseModel: types.BaseModel{ID: id, TenantID: "t1", CompanyID: "c1"},
			ProductID: "shirt", VariantID: variantID, WarehouseID: "w1", QuantityOnHand: qty, QuantityAvailable: qty,
		}
	}
	foreignLevel := level("sl-foreign", "v-foreign", 999)
	foreignLevel.CompanyID = "c2"
	seedStockLevels(t, mock, level("sl-1", "v-small", 2), level("sl-2", "v-medium", 3), level("sl-3", "v-large", 5), foreignLevel)
	svc := NewService(inventoryTestDeps(crud.NewCRUDPort(&totalOnRequestRepo{mock})))

	onHandByVariant := map[string]float64{}
	for page := 1; page <= 2; page++ {
		out, err := svc.GetWarehouseStock(ctx, types.GetWarehouseStockRequest{WarehouseID: "w1", Page: page, Size: 2})
		if err != nil {
			t.Fatal(err)
		}
		if out.Total != 3 {
			t.Fatalf("page %d total = %d, want the warehouse's 3 rows", page, out.Total)
		}
		for _, item := range out.Items {
			onHandByVariant[item.VariantID] = item.QuantityOnHand
		}
	}
	if len(onHandByVariant) != 3 || onHandByVariant["v-small"] != 2 || onHandByVariant["v-medium"] != 3 || onHandByVariant["v-large"] != 5 {
		t.Fatalf("warehouse stock by variant = %v, want one row per variant", onHandByVariant)
	}
}

// countApprovalService is a completed count of one line in w-src (see
// transferTestService), with a recording ledger.
func countApprovalService(t *testing.T, item map[string]any) (*DefaultService, *testutil.MockEntityRepository, *recordingLandedCostFinance, context.Context) {
	t.Helper()
	svc, repo, ctx := transferTestService(t)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	repo.Seed("StockCount", map[string]any{
		"id": "sc-1", "tenant_id": "t1", "company_id": "c1", "warehouse_id": "w-src", "status": "completed",
	})
	line := map[string]any{"id": "sci-1", "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-1"}
	for k, v := range item {
		line[k] = v
	}
	repo.Seed("StockCountItem", line)
	fin := &recordingLandedCostFinance{}
	impl := svc.(*DefaultService)
	impl.finance = fin
	return impl, repo, fin, ctx
}

// Serial or batch tracking can be switched on for one variant only: a count
// variance of that variant cannot say which serials moved, so it is refused.
func TestApproveStockCount_RefusesVariantTrackedOnItsOwn(t *testing.T) {
	svc, repo, _, ctx := countApprovalService(t, map[string]any{
		"product_id": "p1", "product_variant_id": "v-serial", "expected_quantity": 4.0, "counted_quantity": 3.0, "variance": -1.0,
	})
	repo.Seed("ProductVariant", map[string]any{
		"id": "v-serial", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "track_serial_numbers": true,
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-serial", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "product_variant_id": "v-serial",
		"warehouse_id": "w-src", "quantity_on_hand": 4.0, "quantity_available": 4.0,
	})
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-1"}); !apperr.IsBadRequest(err) {
		t.Fatalf("variance of a serial-tracked variant: want validation error, got %v", err)
	}
	if got := onHand(t, repo, "sl-serial"); got != 4 {
		t.Fatalf("on hand = %v, want 4 (no serial was named)", got)
	}
}

// A count line of a product that does not track inventory moves no stock, so
// approval books no inventory value for it.
func TestApproveStockCount_BooksNoValueForUntrackedProduct(t *testing.T) {
	svc, repo, fin, ctx := countApprovalService(t, map[string]any{
		"product_id": "delivery", "expected_quantity": 0.0, "counted_quantity": 2.0, "variance": 2.0,
	})
	repo.Seed("Product", map[string]any{
		"id": "delivery", "tenant_id": "t1", "company_id": "c1", "cost_price": 30.0, "track_inventory": false,
	})
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-1"}); err != nil {
		t.Fatal(err)
	}
	if len(fin.entries) != 0 {
		t.Fatalf("a variance that moved no stock posted a journal: %+v", fin.entries[0].Lines)
	}
}

// A count an active approval chain covers waits for the chain: submitting it
// creates the approval request, a direct approval is refused, and the chain's
// approval posts the variance; cancelling a waiting count closes its request.
func TestStockCount_ApprovalChainRoutesAndDecides(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	repo.Seed("ApprovalChain", map[string]any{
		"id": "chain-1", "tenant_id": "t1", "company_id": "c1", "name": "Counts", "record_type": "stock_count",
		"is_active": true, "stages": []any{map[string]any{
			"name": "Review", "approver": map[string]any{"type": "role", "role": "supervisor"}, "required_approvals": 1,
		}},
	})
	submit := func() string {
		t.Helper()
		out, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
			WarehouseID: "w-src", Status: "completed",
			Items: []map[string]any{{"product_id": "p1", "counted_quantity": 7.0}},
		})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		requests, _, err := repo.List(ctx, "ApprovalWorkflow", map[string]any{"entity_id": out.StockCountID}, 10, 0)
		if err != nil || len(requests) != 1 || requests[0]["entity_type"] != "stock_count" || requests[0]["status"] != "pending" {
			t.Fatalf("approval requests = %v, %v", requests, err)
		}
		return out.StockCountID
	}

	waiting := submit()
	if _, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: waiting}); !apperr.IsConflict(err) {
		t.Fatalf("direct approval of a chained count: err = %v", err)
	}
	if err := svc.(*DefaultService).applyStockCountChainOutcome(ctx, waiting, "approved", ""); err != nil {
		t.Fatalf("chain approval: %v", err)
	}
	if got := onHand(t, repo, "sl-src"); got != 7 {
		t.Fatalf("on-hand after chain approval = %v, want 7", got)
	}

	cancelled := submit()
	if _, err := svc.CancelStockCount(ctx, types.CancelStockCountRequest{StockCountID: cancelled}); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	requests, _, _ := repo.List(ctx, "ApprovalWorkflow", map[string]any{"entity_id": cancelled}, 10, 0)
	if len(requests) != 1 || requests[0]["status"] != "cancelled" {
		t.Fatalf("request of a cancelled count = %v", requests)
	}
}

// A difference on a serial-tracked item cannot be approved (which serials
// went?), so recording it is refused; the counter takes it to an adjustment.
// A tracked item that matches the books is counted as usual.
func TestCreateStockCount_RefusesADifferenceOnATrackedItem(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	repo.ListFilterFunc = filterInventoryList
	repo.Seed("ProductVariant", map[string]any{
		"id": "v-serial", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "track_serial_numbers": true,
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-serial", "tenant_id": "t1", "company_id": "c1", "product_id": "p1", "product_variant_id": "v-serial",
		"warehouse_id": "w-src", "quantity_on_hand": 4.0, "quantity_available": 4.0,
	})
	count := func(counted float64) error {
		_, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
			WarehouseID: "w-src",
			Items:       []map[string]any{{"product_id": "p1", "product_variant_id": "v-serial", "counted_quantity": counted}},
		})
		return err
	}
	if err := count(3); !apperr.IsBadRequest(err) {
		t.Fatalf("difference on a serial-tracked variant: want validation error, got %v", err)
	}
	if err := count(4); err != nil {
		t.Fatalf("a tracked line that matches the books: %v", err)
	}

	// Refused count with multiple tracked products/variants names ALL of them.
	repo.Seed("Product", map[string]any{
		"id": "p-batch", "tenant_id": "t1", "company_id": "c1", "name": "Vitamin Syrup", "track_batches": true,
	})
	repo.Seed("StockLevel", map[string]any{
		"id": "sl-batch", "tenant_id": "t1", "company_id": "c1", "product_id": "p-batch",
		"warehouse_id": "w-src", "quantity_on_hand": 5.0, "quantity_available": 5.0,
	})
	_, multiErr := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src",
		Items: []map[string]any{
			{"product_id": "p1", "product_variant_id": "v-serial", "counted_quantity": 3.0},
			{"product_id": "p-batch", "counted_quantity": 2.0},
		},
	})
	if !apperr.IsBadRequest(multiErr) || !strings.Contains(multiErr.Error(), "Vitamin Syrup") || !strings.Contains(multiErr.Error(), "serial- or batch-tracked") {
		t.Fatalf("multi tracked error = %v, want all tracked item names", multiErr)
	}
}

// Deleting a count that waits for its approval chain closes its request: no
// approver is left with a request whose count can be neither approved nor
// rejected.
func TestStockCount_DeletingAWaitingCountClosesItsRequest(t *testing.T) {
	svc, repo, ctx := transferTestService(t)
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
	repo.Seed("ApprovalChain", map[string]any{
		"id": "chain-1", "tenant_id": "t1", "company_id": "c1", "name": "Counts", "record_type": "stock_count",
		"is_active": true, "stages": []any{map[string]any{
			"name": "Review", "approver": map[string]any{"type": "role", "role": "supervisor"}, "required_approvals": 1,
		}},
	})
	out, err := svc.CreateStockCount(ctx, types.CreateStockCountRequest{
		WarehouseID: "w-src", Status: "completed",
		Items: []map[string]any{{"product_id": "p1", "counted_quantity": 7.0}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.StockCounts().Delete(ctx, out.StockCountID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	requests, _, _ := repo.List(ctx, "ApprovalWorkflow", map[string]any{"entity_id": out.StockCountID}, 10, 0)
	if len(requests) != 1 || requests[0]["status"] != "cancelled" {
		t.Fatalf("request of a deleted count = %v, want cancelled", requests)
	}
	if got := onHand(t, repo, "sl-src"); got != 10 {
		t.Fatalf("on-hand after deleting the count = %v, want 10", got)
	}
}
