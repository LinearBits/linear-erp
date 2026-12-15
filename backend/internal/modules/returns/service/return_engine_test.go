package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type crudSalesLookup struct {
	repo plugincaps.CRUDPort
}

func (p crudSalesLookup) GetSaleWithItems(context.Context, string, string, string) ([]plugincaps.SaleItemInfo, error) {
	return nil, plugincaps.ErrCapabilityUnavailable
}
func (p crudSalesLookup) GetSale(ctx context.Context, _, _, saleID string) (map[string]any, error) {
	return p.repo.Get(ctx, "Sale", saleID)
}
func (p crudSalesLookup) ListSales(context.Context, map[string]any, int32, int32) ([]map[string]any, int64, error) {
	return nil, 0, plugincaps.ErrCapabilityUnavailable
}
func (p crudSalesLookup) ListReturns(ctx context.Context, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	return p.repo.List(ctx, "Return", filters, limit, offset)
}
func (p crudSalesLookup) ProductSoldQuantity(context.Context, string, string, string) (float64, int64, error) {
	return 0, 0, plugincaps.ErrCapabilityUnavailable
}
func testReturnEngine(repo *testutil.MockEntityRepository) *ReturnEngine {
	crudPort := crud.NewCRUDPort(repo)
	return NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crudPort}, authztest.RealAuthorizationPort())
}

func TestReturnEngine_RejectsInvalidSaleLines(t *testing.T) {
	cases := []struct {
		name string
		line map[string]any
		want string
	}{
		{"missing amount", map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0}, "line_total"},
		{"nonfinite amount", map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": "NaN"}, "line_total"},
		{"oversized amount", map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": math.MaxFloat64}, "line_total"},
		{"negative amount", map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": -10.0}, "line_total"},
		{"invalid tax", map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10.0, "tax_total": "invalid"}, "tax_total"},
		{"oversized tax", map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10.0, "tax_total": math.MaxFloat64}, "tax_total"},
		{"invalid quantity", map[string]any{"product_id": "p1", "quantity": "invalid", "line_total": 10.0}, "quantity"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Sale", map[string]any{
				"id": "sale-invalid-line", "tenant_id": "t1", "company_id": "c1", "status": "completed",
				"created_at": time.Now().UTC().Format(time.RFC3339),
				"items":      []any{tc.line},
			})
			_, err := testReturnEngine(repo).ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
				SaleID: "sale-invalid-line", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
				SkipRefundAuthority: true,
			})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("invalid sale line was accepted: %v", err)
			}
		})
	}
}

func TestReturnEngine_ValidateReturn_Success(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	now := time.Now().UTC().Format(time.RFC3339)
	repo.Seed("Sale", map[string]any{
		"id": "sale-r1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": now,
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 5.0, "unit_price": 10.0, "line_total": 50.0},
		},
	})
	e := testReturnEngine(repo)
	// BaseRoleType drives RoleLimits resolution (CheckPermissionWithLimits uses the
	// enriched base role, falling back to Role). "admin" alone is not a key in the
	// roleLimits map, so it would resolve to the viewer fallback (CanRefund:false)
	// and the refund-permission guard would reject this legitimate return. A
	// tenant_admin base role grants CanRefund, matching production for an admin user.
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", BaseRoleType: "tenant_admin"},
	)
	out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-r1",
		Items: []plugincaps.ReturnItemItem{
			{ProductID: "p1", Quantity: 2.0},
		},
		Reason: "changed mind",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Valid {
		t.Fatalf("%+v", out)
	}
	if out.NetRefund != 20 {
		t.Fatalf("%+v", out)
	}
}

func TestReturnEngine_ValidateReturn_VoidedSale(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-v", "tenant_id": "t1", "company_id": "c1", "status": "voided",
		"created_at": time.Now().UTC().Format(time.RFC3339),
	})
	e := testReturnEngine(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-v",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1.0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid {
		t.Fatalf("%+v", out)
	}
}

func TestReturnEngine_InvalidSaleTimestamp_ReturnsValidationError(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-bad-ts", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": "not-a-real-date-format",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 9.99, "line_total": 19.98},
		},
	})
	e := testReturnEngine(repo)
	ctx := tenant.WithScope(
		context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"},
	)
	_, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-bad-ts",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if err == nil {
		t.Fatal("expected validation error for unparseable sale date")
	}
}

func TestReturnEngine_DateOnlyParsesSaleDate(t *testing.T) {
	on := time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly)
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-do", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": on,
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 10.0, "line_total": 20.0},
		},
	})
	e := testReturnEngine(repo)
	ctx := tenant.WithScope(context.Background(), testutil.RefundScope())
	out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID:           "sale-do",
		ReturnWindowDays: 30,
		Items:            []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		Reason:           "wrong size",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Valid {
		t.Fatalf("expected valid return window with date-only sale_date, got %+v", out)
	}
}

func TestReturnEngine_ValidateReturn_rejectsMissingSaleDate(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-nodate", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 10.0, "line_total": 20.0},
		},
	})
	e := testReturnEngine(repo)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-nodate",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid {
		t.Fatalf("expected invalid without sale date, got %+v", out)
	}
}

func TestReturnEngine_MultiDistinctVariantsRequireExplicitVariantLine(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-mv", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items": []any{
			map[string]any{"product_id": "pX", "product_variant_id": "v-a", "quantity": 1, "line_total": 10},
			map[string]any{"product_id": "pX", "variant_id": "v-b", "quantity": 1, "line_total": 12},
		},
	})
	e := testReturnEngine(repo)
	ctx := tenant.WithScope(context.Background(), testutil.RefundScope())
	out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-mv",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "pX", Quantity: 1}},
		Reason: "duplicate issue",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid {
		t.Fatalf("expected ambiguity failure, got %+v", out)
	}
	out, err = e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-mv",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "pX", VariantID: "v-a", Quantity: 1}},
		Reason: "duplicate issue",
	})
	if err != nil || !out.Valid || len(out.Items) != 1 || out.Items[0].VariantID != "v-a" || out.Items[0].NetRefund != 10 {
		t.Fatalf("variant alias did not resolve: result=%+v err=%v", out, err)
	}
}

// Cumulative-return gate (F-005): with 10 originally sold and 5 already returned,
// a second return of 7 exceeds the remaining 5 and must be rejected.
func TestReturnEngine_ValidateReturn_RejectsCumulativeOverOriginalQty(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	now := time.Now().UTC().Format(time.RFC3339)
	repo.Seed("Sale", map[string]any{
		"id": "sale-cum", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": now,
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 10.0, "unit_price": 10.0, "line_total": 100.0},
		},
	})
	repo.Seed("Return", map[string]any{
		"id": "ret-prior", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-cum",
		"status": "completed",
		"items": []any{
			map[string]any{"product_id": "p1", "quantity_returned": 5.0},
		},
	})

	e := testReturnEngine(repo)
	ctx := tenant.WithScope(context.Background(), testutil.RefundScope())

	out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-cum",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 7.0}},
		Reason: "too many",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid {
		t.Fatalf("expected cumulative return over original qty to be rejected, got %+v", out)
	}

	ok, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-cum",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 5.0}},
		Reason: "within limit",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ok.Valid {
		t.Fatalf("expected remaining 5 to be returnable, got %+v", ok)
	}
}

func TestReturnEngine_ValidateReturn_RejectsInvalidPriorItems(t *testing.T) {
	for _, tc := range []struct {
		name      string
		items     any
		saleItems any
	}{
		{name: "invalid JSON", items: "{not-json"},
		{name: "missing quantity", items: []any{map[string]any{"product_id": "p1"}}},
		{name: "unknown product", items: []any{map[string]any{"product_id": "other", "quantity_returned": 1.0}}},
		{name: "more than sold", items: []any{map[string]any{"product_id": "p1", "quantity_returned": 11.0}}},
		{
			name:  "ambiguous prior variant",
			items: []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0}},
			saleItems: []any{
				map[string]any{"product_id": "p1", "variant_id": "v1", "quantity": 5.0, "line_total": 50.0},
				map[string]any{"product_id": "p1", "variant_id": "v2", "quantity": 5.0, "line_total": 50.0},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			saleItems := tc.saleItems
			if saleItems == nil {
				saleItems = []any{map[string]any{"product_id": "p1", "quantity": 10.0, "line_total": 100.0}}
			}
			repo.Seed("Sale", map[string]any{
				"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
				"created_at": time.Now().UTC().Format(time.RFC3339),
				"items":      saleItems,
			})
			repo.Seed("Return", map[string]any{
				"id": "prior", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "status": "completed", "items": tc.items,
			})
			ctx := tenant.WithScope(context.Background(), testutil.RefundScope())
			_, err := testReturnEngine(repo).ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
				SaleID: "sale-1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}, Reason: "damaged",
			})
			if apperr.ToCode(err) != apperr.CodeValidation {
				t.Fatalf("invalid prior return accepted: %v", err)
			}
		})
	}
}

func TestReturnEngine_ValidateReturn_IgnoresCancelledPriorReturn(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10.0}},
	})
	repo.Seed("Return", map[string]any{
		"id": "cancelled", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1",
		"status": "cancelled", "items": []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0}},
	})
	ctx := tenant.WithScope(context.Background(), testutil.RefundScope())
	out, err := testReturnEngine(repo).ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}, Reason: "damaged",
	})
	if err != nil || !out.Valid {
		t.Fatalf("cancelled return reduced available quantity: result=%+v err=%v", out, err)
	}
}

func TestReturnEngine_ValidateReturn_ReadsPriorJSONBytes(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 10.0, "line_total": 100.0}},
	})
	repo.Seed("Return", map[string]any{
		"id": "prior", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "status": "completed",
		"items": []byte(`[{"product_id":"p1","quantity_returned":5}]`),
	})
	ctx := tenant.WithScope(context.Background(), testutil.RefundScope())
	out, err := testReturnEngine(repo).ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 7}}, Reason: "damaged",
	})
	if err != nil || out.Valid {
		t.Fatalf("prior JSON bytes were not counted: result=%+v err=%v", out, err)
	}
}

type stubPriorReturnsSalesLookup struct {
	crudSalesLookup
	returns []map[string]any
}

type zeroTotalPagedReturnsLookup struct {
	crudSalesLookup
	returns []map[string]any
}

func (p zeroTotalPagedReturnsLookup) ListReturns(_ context.Context, _ map[string]any, limit, offset int32) ([]map[string]any, int64, error) {
	if int(offset) >= len(p.returns) {
		return nil, 0, nil
	}
	end := min(int(offset+limit), len(p.returns))
	return p.returns[int(offset):end], 0, nil
}

func TestPriorReturnsScanContinuesWhenListOmitsTotal(t *testing.T) {
	returns := make([]map[string]any, 501)
	for i := range returns[:500] {
		returns[i] = map[string]any{"status": "cancelled"}
	}
	returns[500] = map[string]any{
		"status": plugincaps.ReturnStatusCompleted,
		"items":  []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0}},
	}
	engine := &ReturnEngine{salesLookup: zeroTotalPagedReturnsLookup{returns: returns}}
	lines := []returnOpenLine{{ProductID: "p1", Qty: 1, Remaining: 1, Net: 10}}
	if err := engine.applyPriorReturnsToOpenLines(context.Background(), lines, "t1", "c1", "sale-1"); err != nil {
		t.Fatal(err)
	}
	if lines[0].Remaining != 0 {
		t.Fatalf("second page of prior returns was missed: remaining=%v", lines[0].Remaining)
	}
}

func TestPriorReturnsScanFailsClosedAtRepositoryOffsetLimit(t *testing.T) {
	returns := make([]map[string]any, 100501)
	cancelled := map[string]any{"status": "cancelled"}
	for i := range returns {
		returns[i] = cancelled
	}
	engine := &ReturnEngine{salesLookup: zeroTotalPagedReturnsLookup{returns: returns}}
	lines := []returnOpenLine{{ProductID: "p1", Qty: 1, Remaining: 1, Net: 10}}
	if err := engine.applyPriorReturnsToOpenLines(context.Background(), lines, "t1", "c1", "sale-1"); !apperr.IsConflict(err) {
		t.Fatalf("unverifiable prior returns must fail closed, got %v", err)
	}
}

func (p stubPriorReturnsSalesLookup) ListReturns(_ context.Context, filters map[string]any, _, _ int32) ([]map[string]any, int64, error) {
	includeItems := false
	if fields, ok := filters["__fields"].([]string); ok {
		for _, field := range fields {
			if field == "items" {
				includeItems = true
				break
			}
		}
	}
	rows := make([]map[string]any, 0, len(p.returns))
	for _, ret := range p.returns {
		row := map[string]any{"id": ret["id"], "status": ret["status"], "voided": ret["voided"], "voided_at": ret["voided_at"]}
		if includeItems {
			row["items"] = ret["items"]
		}
		rows = append(rows, row)
	}
	return rows, int64(len(rows)), nil
}

func TestReturnEngine_ValidateReturn_UsesSalesLookupForPriorReturns(t *testing.T) {
	base := testutil.NewMockEntityRepository()
	base.Seed("Sale", map[string]any{
		"id": "sale-port", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 10.0, "unit_price": 10.0, "line_total": 100.0},
		},
	})
	repo := &listFailRepo{MockEntityRepository: base, failEntity: "Return"}
	crudPort := crud.NewCRUDPort(repo)
	lookup := stubPriorReturnsSalesLookup{
		crudSalesLookup: crudSalesLookup{repo: crudPort},
		returns: []map[string]any{{
			"id": "ret-port", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-port",
			"status": "completed",
			"items": []any{
				map[string]any{"product_id": "p1", "quantity_returned": 5.0},
			},
		}},
	}
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), lookup, authztest.RealAuthorizationPort())
	ctx := tenant.WithScope(context.Background(), testutil.RefundScope())

	out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-port",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 7.0}},
		Reason: "too many",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Valid {
		t.Fatalf("expected typed prior-return lookup to reject cumulative over-return, got %+v", out)
	}
}

// listFailRepo fails List for a single entity so ValidateReturn can prove fail-closed behavior.
type listFailRepo struct {
	*testutil.MockEntityRepository
	failEntity string
}

func (r *listFailRepo) List(
	ctx context.Context,
	entity string,
	filters map[string]any,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	if entity == r.failEntity {
		return nil, 0, errors.New("simulated list failure")
	}
	return r.MockEntityRepository.List(ctx, entity, filters, limit, offset)
}

func TestReturnEngine_ValidateReturn_FailsClosedWhenPriorReturnsListErrors(t *testing.T) {
	base := testutil.NewMockEntityRepository()
	now := time.Now().UTC().Format(time.RFC3339)
	base.Seed("Sale", map[string]any{
		"id": "sale-fail", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": now,
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 5.0, "unit_price": 10.0, "line_total": 50.0},
		},
	})
	repo := &listFailRepo{MockEntityRepository: base, failEntity: "Return"}
	crudPort := crud.NewCRUDPort(repo)
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crudPort}, authztest.RealAuthorizationPort())
	ctx := tenant.WithScope(context.Background(), testutil.RefundScope())

	_, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-fail",
		Items:  []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1.0}},
		Reason: "db down",
	})
	if err == nil {
		t.Fatal("expected error when prior returns list fails")
	}
}

func TestReturnEngine_VoidedPriorReturnLeavesItsUnitsOpen(t *testing.T) {
	engine := &ReturnEngine{salesLookup: stubPriorReturnsSalesLookup{returns: []map[string]any{{
		"id": "ret-void", "status": "completed", "voided": true, "voided_at": "2026-12-01T10:00:00Z",
		"items": []any{map[string]any{"product_id": "p1", "quantity_returned": 2.0}},
	}, {
		"id": "ret-live", "status": "completed",
		"items": []any{map[string]any{"product_id": "p1", "quantity_returned": 1.0}},
	}}}}
	lines := []returnOpenLine{{ProductID: "p1", Qty: 3, Remaining: 3, Net: 30}}
	if err := engine.applyPriorReturnsToOpenLines(context.Background(), lines, "t1", "c1", "sale-1"); err != nil {
		t.Fatal(err)
	}
	if lines[0].Remaining != 2 {
		t.Fatalf("remaining = %v, want 2: only the standing return counts", lines[0].Remaining)
	}
}
