package service

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// asFloat coerces a snapshot map value (native float64 or stringified) to float64.
func asFloat(v any) float64 { return conv.ToFloat64(v) }

// asString stringifies a snapshot map value.
func asString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// decodeSnapshotPayload unmarshals the snapshot raw_payload (stored as
// json.RawMessage by the EOD writer) into a map for assertions.
func decodeSnapshotPayload(t *testing.T, v any) map[string]any {
	t.Helper()
	var b []byte
	switch raw := v.(type) {
	case json.RawMessage:
		b = raw
	case []byte:
		b = raw
	case string:
		b = []byte(raw)
	default:
		t.Fatalf("unexpected raw_payload type %T", v)
	}
	out := map[string]any{}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("decode raw_payload: %v", err)
	}
	return out
}

func TestDefaultService_GetPosUsers(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if out.Total != 0 {
		t.Errorf("expected total 0; got %v", out.Total)
	}
	if out.Page != 1 {
		t.Errorf("expected page 1; got %v", out.Page)
	}
	if out.Size != pagination.DefaultPageSize {
		t.Errorf("expected size %d; got %v", pagination.DefaultPageSize, out.Size)
	}
	if len(out.Items) != 0 {
		t.Errorf("expected empty items; got len=%d", len(out.Items))
	}
}

func TestDefaultService_GetPosUsers_IncludesStandaloneAndLinked(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-1",
			"user_id":           "user-1",
			"pos_role":          "cashier",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-2",
			"user_id":           "",
			"pos_role":          "cashier",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-3",
			"user_id":           "user-3",
			"pos_role":          "manager",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)

	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 3 {
		t.Fatalf("expected 3 items (linked + standalone with pos_role); got %d", len(out.Items))
	}
	wantRoles := map[string]string{"user-1": "cashier", "user-3": "manager", "": "cashier"}
	for _, item := range out.Items {
		uid := item.UserID
		got := item.POSRole
		if wantRoles[uid] != got {
			t.Fatalf("POS role for user_id=%q: want %q got %q", uid, wantRoles[uid], got)
		}
	}
}

// The till's staff picker is readable by every till user: it carries no pay.
func TestDefaultService_GetPosUsers_LeavesPayOut(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier"})
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Employee", map[string]any{
		"id": "emp-paid", "tenant_id": "t1", "company_id": "c1", "full_name": "Paid Cashier", "pos_role": "cashier",
		"employment_status": "active", "salary": 9000.0, "hourly_rate": 55.0,
	})
	out, err := newPOSTestService(repo).GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	found := false
	for _, emp := range out.Items {
		if emp.ID == "emp-paid" {
			found = true
		}
		if emp.Salary != 0 || emp.HourlyRate != nil {
			t.Fatalf("till staff picker carries pay: %+v", emp)
		}
	}
	if !found {
		t.Fatalf("till staff = %+v, want emp-paid listed", out.Items)
	}
}

func TestDefaultService_GetPosUsers_UsesHRPosRole(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-m",
			"user_id":           "user-m",
			"pos_role":          "manager",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)

	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("expected 1 item; got %d", len(out.Items))
	}
	if out.Items[0].POSRole != "manager" {
		t.Fatalf("want employee HR pos_role manager; got %q", out.Items[0].POSRole)
	}
}

func TestDefaultService_GetPosUsers_LinkedEligibleViaHRWithoutUserRoles(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-q",
			"user_id":           "user-no-role",
			"pos_role":          "cashier",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)

	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("expected 1 item when HR pos_role alone grants POS; got %d", len(out.Items))
	}
	if out.Items[0].POSRole != "cashier" {
		t.Fatalf("want cashier from HR; got %q", out.Items[0].POSRole)
	}
}

func TestDefaultService_GetPosUsers_ExcludesLinkedWhenHRPosRoleNotTerminal(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-x",
			"user_id":           "user-cashier",
			"pos_role":          "accountant",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)

	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 0 {
		t.Fatalf("cashier login lists HR pos_role terminal roles only; expected 0 items; got %d", len(out.Items))
	}
}

func TestDefaultService_GetPosUsers_ExcludesLinkedWithoutHRPosRole(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Employee", map[string]any{
		"id": "emp-no-hr-role", "user_id": "user-cashier-only", "pos_role": "",
		"tenant_id": "t1", "company_id": "c1", "status": "active", "employment_status": "active",
	})

	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 0 {
		t.Fatalf("cashier login lists HR pos_role terminal roles only; expected 0 items; got %d", len(out.Items))
	}
}

func TestDefaultService_GetPosUsers_DeduplicatesByUserID(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)

	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-a",
			"user_id":           "user-dup",
			"pos_role":          "cashier",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-b",
			"user_id":           "user-dup",
			"pos_role":          "cashier",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-c",
			"user_id":           "user-other",
			"pos_role":          "cashier",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)

	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 2 {
		t.Fatalf("expected 2 items after dedupe by user_id; got %d", len(out.Items))
	}
	if out.Total != 2 {
		t.Fatalf("expected total 2; got %v", out.Total)
	}
}

// Till staff are filtered out of all active employees before paging. Paging
// the employees first returned an empty picker when the cashiers sat past the
// first page, and reported the page's count as the total.
func TestDefaultService_GetPosUsers_FindsTillStaffPastTheFirstEmployeePage(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	for i := 0; i < pagination.DefaultPageSize+5; i++ {
		repo.Seed("Employee", map[string]any{
			"id": fmt.Sprintf("office-%03d", i), "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
		})
	}
	for _, id := range []string{"till-1", "till-2", "till-3"} {
		repo.Seed("Employee", map[string]any{
			"id": id, "pos_role": "cashier", "tenant_id": "t1", "company_id": "c1", "employment_status": "active",
		})
	}
	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 3 || out.Total != 3 {
		t.Fatalf("items = %d, total = %d; want the 3 cashiers", len(out.Items), out.Total)
	}
	paged, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{Page: 2, Size: 2})
	if err != nil {
		t.Fatalf("GetPosUsers page 2: %v", err)
	}
	if len(paged.Items) != 1 || paged.Total != 3 {
		t.Fatalf("page 2: items = %d, total = %d; want the last cashier of 3", len(paged.Items), paged.Total)
	}
}

func TestDefaultService_GetPosUsers_AppliesRequestCompanyScope(t *testing.T) {
	// Mirrors ERP/POS callers: JWT has tenant_id only; company_id comes from the payload.
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1", Role: "tenant_admin"})
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Employee", map[string]any{
		"id": "emp-1", "user_id": "user-1", "pos_role": "cashier",
		"tenant_id": "t1", "company_id": "c1", "employment_status": "active",
	})
	svc := withPOSRoleUsers(newPOSTestService(repo))

	out, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{CompanyID: "c1"})
	if err != nil {
		t.Fatalf("GetPosUsers: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("expected 1 POS-eligible employee; got %d", len(out.Items))
	}
}

func TestDefaultService_GetPosUsers_DeniesUnauthorizedRole(t *testing.T) {
	// customer role (u1) should NOT have POS access
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "customer"},
	)

	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed(
		"Employee",
		map[string]any{
			"id":                "emp-1",
			"user_id":           "user-1",
			"pos_role":          "cashier",
			"tenant_id":         "t1",
			"company_id":        "c1",
			"status":            "active",
			"employment_status": "active",
		},
	)

	svc := withPOSRoleUsers(newPOSTestService(repo))

	_, err := svc.GetPosUsers(ctx, types.GetPosUsersRequest{})
	if err == nil {
		t.Fatal("expected error for unauthorized role; got nil")
	}
	if !apperr.IsForbidden(err) {
		t.Fatalf("expected forbidden error; got %v", err)
	}
}

func TestDefaultService_CloseSession_ClosesSessionWhenExists(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	svc := newPOSTestService(repo)

	out, err := svc.CloseSession(ctx, "sess-1", map[string]any{})
	if err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	session, _ := out.(map[string]any)["session"].(map[string]any)
	if session["status"] != "closed" || session["closed_at"] == nil {
		t.Fatalf("expected a closed session with closed_at; got %v", session)
	}
}

func TestDefaultService_CloseSession_InvalidatesCache(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "status": "open", "cashier_id": "emp-u1"})
	svcDeps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Registry: func() pluginkit.ServiceRegistry {
		r := pluginkit.NewServiceRegistry()
		return r
	}(), Redis: rdb, TxMgr: testutil.NoOpTxManager{}})
	svc := NewService(svcDeps, testPOSRepo(repo))
	overridePort(svcDeps.Registry, plugincaps.CapHRLookup, plugincaps.NewCRUDHRLookup(crud.NewCRUDPort(repo)))
	overridePort(svcDeps.Registry, plugincaps.CapFinanceLookup, TestBaseCurrencyLookup{Code: "USD"})

	// Version should start at 0 (or empty)
	vKey := "cache:v:t1:c1:CashierSession"
	if mr.Exists(vKey) {
		t.Errorf("expected version key to not exist yet")
	}

	if _, err = svc.CloseSession(ctx, "sess-1", map[string]any{}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}

	// Version should be 1
	gotRdb, errRdb := rdb.Get(ctx, vKey).Result()
	t.Logf("Rdb: val=%q err=%v", gotRdb, errRdb)
	got, errMr := mr.Get(vKey)
	t.Logf("Mr: val=%q err=%v", got, errMr)
	if got != "1" {
		t.Errorf("expected cache version 1; got %q. Keys: %v", got, mr.Keys())
	}
}

// TestDefaultService_CloseSession_CreatesEODSnapshot asserts B-007: closing a session
// materializes exactly one end_of_day_snapshots row carrying the session totals,
// payment breakdown, tax summary and variance.
func TestDefaultService_CloseSession_CreatesEODSnapshot(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
		"status": "open", "opening_balance": 100.0, "closing_balance": 305.0,
		"expected_balance": 300.0, "variance": 5.0,
		"total_sales": 200.0, "total_refunds": 0.0, "total_cash": 150.0, "total_card": 50.0,
	})
	// One cash sale in the session contributes the tax summary and tender breakdown.
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"status": "completed", "payment_method": "cash", "total": 150.0, "tax": 12.0,
	})
	seedSalePayment(repo, map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "payment_method": "cash", "total": 150.0})
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	svc := newPOSTestService(repo)

	close := map[string]any{"session_update": map[string]any{"closing_balance": 305.0, "notes": "Customer overpaid"}}
	if _, err := svc.CloseSession(ctx, "sess-1", close); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	// A replayed close is a conflict and must not create a second snapshot.
	if _, err := svc.CloseSession(ctx, "sess-1", close); !apperr.IsConflict(err) {
		t.Fatalf("CloseSession (replay) = %v, want conflict", err)
	}

	snaps, total, err := repo.List(ctx, "endofdaysnapshot", map[string]any{"session_id": "sess-1"}, 10, 0)
	if err != nil {
		t.Fatalf("list snapshots: %v", err)
	}
	if total != 1 || len(snaps) != 1 {
		t.Fatalf("expected exactly 1 EOD snapshot; got %d", total)
	}
	snap := snaps[0]
	if got := asFloat(snap["total_sales"]); got != 200.0 {
		t.Errorf("snapshot total_sales = %v; want 200", got)
	}
	if got := asFloat(snap["total_cash"]); got != 150.0 {
		t.Errorf("snapshot total_cash = %v; want 150", got)
	}
	if got := asFloat(snap["total_card"]); got != 50.0 {
		t.Errorf("snapshot total_card = %v; want 50", got)
	}
	if asString(snap["company_id"]) != "c1" || asString(snap["register_id"]) != "reg-1" {
		t.Errorf("snapshot scope mismatch: company=%v register=%v", snap["company_id"], snap["register_id"])
	}

	// raw_payload carries variance and the derived tax summary: expected cash is
	// opening 100 + the cash sale 150 = 250, counted 305, variance 55.
	raw := decodeSnapshotPayload(t, snap["raw_payload"])
	if got := asFloat(raw["variance"]); got != 55.0 {
		t.Errorf("snapshot raw_payload.variance = %v; want 55", got)
	}
	taxSummary, _ := raw["tax_summary"].(map[string]any)
	if taxSummary == nil || asFloat(taxSummary["total_tax"]) != 12.0 {
		t.Errorf("snapshot raw_payload.tax_summary.total_tax mismatch: %v", raw["tax_summary"])
	}
}

// BWC-508: replayed POS session close must not duplicate end-of-day snapshots.
func TestCloseSession_ReplayDoesNotDuplicateSnapshot_BWC508(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-1", "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1", "status": "open",
	})
	repo.Seed("Register", map[string]any{"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "status": "open"})
	svc := newPOSTestService(repo)

	if _, err := svc.CloseSession(ctx, "sess-1", map[string]any{}); err != nil {
		t.Fatalf("CloseSession: %v", err)
	}
	if _, err := svc.CloseSession(ctx, "sess-1", map[string]any{}); !apperr.IsConflict(err) {
		t.Fatalf("CloseSession replay = %v, want conflict", err)
	}
	_, total, err := repo.List(ctx, "endofdaysnapshot", map[string]any{"session_id": "sess-1"}, 10, 0)
	if err != nil {
		t.Fatalf("list snapshots: %v", err)
	}
	if total != 1 {
		t.Fatalf("expected exactly 1 snapshot after replay, got %d", total)
	}
}

func TestDefaultService_AdjustRegisterCash_InvalidatesCache(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	defer mr.Close()

	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("Register", map[string]any{
		"id": "reg-1", "tenant_id": "t1", "company_id": "c1", "current_balance": 0.0,
	})
	deps := POSTestDeps(crud.NewCRUDPort(repo))
	deps.Redis = rdb
	deps.TxMgr = testutil.NoOpTxManager{}
	svc := NewService(deps, testPOSRepo(repo))

	vKey := "cache:v:t1:c1:CashMovement"

	req := RecordDrawerCashRequest{
		RegisterID:     "reg-1",
		MovementType:   "cash_in",
		Amount:         100.0,
		Reason:         "test",
		IdempotencyKey: "cash-1",
	}

	_, err = svc.RecordDrawerCash(ctx, req)
	if err != nil {
		t.Fatalf("AdjustRegisterCash: %v", err)
	}

	got, _ := mr.Get(vKey)
	if got != "1" {
		t.Errorf("expected cache version 1 for types.CashMovement; got %q. Keys: %v", got, mr.Keys())
	}
}

func TestDefaultService_GetSessions_ComputesDisplayBalance(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	repo.Seed("CashierSession", map[string]any{
		"id":              "sess-1",
		"tenant_id":       "t1",
		"company_id":      "c1",
		"register_id":     "reg-1",
		"status":          "open",
		"opening_balance": 100.0,
	})
	repo.Seed("Sale", map[string]any{
		"id":             "sale-1",
		"tenant_id":      "t1",
		"company_id":     "c1",
		"session_id":     "sess-1",
		"register_id":    "reg-1",
		"total":          50.0,
		"payment_method": "cash",
		"status":         "completed",
	})
	seedSalePayment(repo, map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "payment_method": "cash", "total": 50.0})
	svc := newPOSTestService(repo)

	out, err := svc.GetSessions(ctx, types.GetSessionsRequest{CompanyID: "c1", Status: "open"})
	if err != nil {
		t.Fatalf("GetSessions: %v", err)
	}
	if len(out.Sessions) != 1 {
		t.Fatalf("expected 1 session; got %d", len(out.Sessions))
	}
	if out.Sessions[0].DisplayBalance != 150 {
		t.Fatalf("expected display_balance 150; got %v", out.Sessions[0].DisplayBalance)
	}
}

func TestGetSessions_CashierSeesOnlyOwn(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "cashier", EmployeeID: "emp-u1"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	seedCashierEmployee(repo, "emp-u2", "u2")
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-a", "tenant_id": "t1", "company_id": "c1", "cashier_id": "emp-u1",
		"register_id": "reg-1", "status": "open", "opening_balance": 100.0,
	})
	repo.Seed("CashierSession", map[string]any{
		"id": "sess-b", "tenant_id": "t1", "company_id": "c1", "cashier_id": "emp-u2",
		"register_id": "reg-2", "status": "open", "opening_balance": 500.0,
	})
	svc := newPOSTestService(repo)
	out, err := svc.GetSessions(ctx, types.GetSessionsRequest{CompanyID: "c1", Status: "open"})
	if err != nil {
		t.Fatalf("GetSessions: %v", err)
	}
	if len(out.Sessions) != 1 || out.Sessions[0].ID != "sess-a" {
		t.Fatalf("sessions = %+v, want only sess-a", out.Sessions)
	}
}

type countingSessionCashRepo struct {
	types.POSRepository
	singleCash, singleMove, batchCash, batchMove int
}

func (c *countingSessionCashRepo) SumSessionCashSales(ctx context.Context, tenantID, companyID, sessionID string) (float64, error) {
	c.singleCash++
	return c.POSRepository.SumSessionCashSales(ctx, tenantID, companyID, sessionID)
}

func (c *countingSessionCashRepo) SumSessionCashMovements(ctx context.Context, tenantID, companyID, sessionID string) (float64, float64, error) {
	c.singleMove++
	return c.POSRepository.SumSessionCashMovements(ctx, tenantID, companyID, sessionID)
}

func (c *countingSessionCashRepo) SumSessionsCashSales(ctx context.Context, tenantID, companyID string, sessionIDs []string) (map[string]float64, error) {
	c.batchCash++
	return c.POSRepository.SumSessionsCashSales(ctx, tenantID, companyID, sessionIDs)
}

func (c *countingSessionCashRepo) SumSessionsCashMovements(ctx context.Context, tenantID, companyID string, sessionIDs []string) (map[string]float64, map[string]float64, error) {
	c.batchMove++
	return c.POSRepository.SumSessionsCashMovements(ctx, tenantID, companyID, sessionIDs)
}

func TestDefaultService_GetSessions_BatchesExpectedCash(t *testing.T) {
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	repo := testutil.NewMockEntityRepository()
	seedCashierEmployee(repo, "emp-u1", "u1")
	for _, id := range []string{"sess-1", "sess-2"} {
		repo.Seed("CashierSession", map[string]any{
			"id": id, "tenant_id": "t1", "company_id": "c1", "register_id": "reg-1",
			"status": "open", "opening_balance": 100.0,
		})
	}
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-1",
		"register_id": "reg-1", "total": 50.0, "payment_method": "cash", "status": "completed",
	})
	repo.Seed("Sale", map[string]any{
		"id": "sale-2", "tenant_id": "t1", "company_id": "c1", "session_id": "sess-2",
		"register_id": "reg-1", "total": 20.0, "payment_method": "cash", "status": "completed",
	})
	seedSalePayment(repo, map[string]any{"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "payment_method": "cash", "total": 50.0})
	seedSalePayment(repo, map[string]any{"id": "sale-2", "tenant_id": "t1", "company_id": "c1", "payment_method": "cash", "total": 20.0})
	counting := &countingSessionCashRepo{POSRepository: testPOSRepo(repo)}
	svc := NewService(POSTestDeps(crud.NewCRUDPort(repo)), counting)

	out, err := svc.GetSessions(ctx, types.GetSessionsRequest{CompanyID: "c1", Status: "open"})
	if err != nil {
		t.Fatalf("GetSessions: %v", err)
	}
	if counting.batchCash != 1 || counting.batchMove != 1 {
		t.Fatalf("batch cash/move calls = %d/%d, want 1/1", counting.batchCash, counting.batchMove)
	}
	if counting.singleCash != 0 || counting.singleMove != 0 {
		t.Fatalf("single cash/move calls = %d/%d, want 0/0", counting.singleCash, counting.singleMove)
	}
	got := map[string]float64{}
	for _, sess := range out.Sessions {
		got[sess.ID] = sess.DisplayBalance
	}
	if got["sess-1"] != 150 || got["sess-2"] != 120 {
		t.Fatalf("display balances = %v, want sess-1=150 sess-2=120", got)
	}
}

var _ plugincaps.CRUDPort = crud.NewCRUDPort((*testutil.MockEntityRepository)(nil))
