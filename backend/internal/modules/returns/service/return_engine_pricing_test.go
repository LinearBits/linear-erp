package service

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/possettings"

	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

func adminReturnCtx() context.Context {
	return tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", BaseRoleType: "tenant_admin"})
}

func TestReturnOpenLineShareUsesRatioBeforeAmount(t *testing.T) {
	line := returnOpenLine{Qty: math.MaxFloat64, Remaining: math.MaxFloat64, Net: 100}
	if got := line.share(line.Net, line.Qty, 2); got != 100 {
		t.Fatalf("full line share = %v, want 100", got)
	}
}

func TestValidateReturnRejectsOverflowedRefundTotal(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s-overflow", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"currency": "USD", "created_at": time.Now().UTC().Format(time.RFC3339),
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 10_000_000.0, "line_total": 4e16},
			map[string]any{"product_id": "p2", "quantity": 10_000_000.0, "line_total": 4e16},
			map[string]any{"product_id": "p3", "quantity": 10_000_000.0, "line_total": 4e16},
		},
	})
	out, err := testReturnEngine(repo).ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s-overflow", SkipRefundAuthority: true,
		Items: []plugincaps.ReturnItemItem{
			{ProductID: "p1", Quantity: 10_000_000}, {ProductID: "p2", Quantity: 10_000_000}, {ProductID: "p3", Quantity: 10_000_000},
		},
	})
	if err == nil || out != nil && out.Valid {
		t.Fatalf("oversized refund was accepted: response=%+v err=%v", out, err)
	}
}

func TestValidateReturnRejectsRefundBeyondColumnLimit(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s-column-limit", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"currency": "USD", "created_at": time.Now().UTC().Format(time.RFC3339),
		"items": []any{map[string]any{"product_id": "p1", "quantity": 1.0, "line_total": 10_000_000_000.0}},
	})
	out, err := testReturnEngine(repo).ValidateReturn(adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s-column-limit", SkipRefundAuthority: true,
		Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if err == nil || out != nil && out.Valid {
		t.Fatalf("refund beyond returns.total range was accepted: response=%+v err=%v", out, err)
	}
}

func validateOne(t *testing.T, e *ReturnEngine, ctx context.Context, req plugincaps.ValidateReturnRequest) *plugincaps.ValidateReturnResponse {
	t.Helper()
	out, err := e.ValidateReturn(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestValidateReturn_SaleStatusGate(t *testing.T) {
	cases := map[string]bool{
		"completed":          true,
		"Completed":          true,
		"partially_refunded": true,
		"pending":            false,
		"parked":             false,
		"Voided":             false,
		" CANCELLED ":        false,
	}
	for status, want := range cases {
		t.Run(status, func(t *testing.T) {
			repo := testutil.NewMockEntityRepository()
			repo.Seed("Sale", map[string]any{
				"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": status,
				"created_at": time.Now().UTC().Format(time.RFC3339),
				"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
			})
			out := validateOne(t, testReturnEngine(repo), adminReturnCtx(), plugincaps.ValidateReturnRequest{
				SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
			})
			if out.Valid != want {
				t.Fatalf("status %q: valid=%v want %v (%s)", status, out.Valid, want, out.Reason)
			}
			if !want && out.ReasonCode != plugincaps.ReturnRefusalSaleNotReturnable {
				t.Fatalf("reason code %q", out.ReasonCode)
			}
		})
	}
}

// A sale priced by the server stores net unit prices, line totals and each
// line's own tax: the order discount must not be applied a second time, and a
// tax-exempt line refunds no tax.
func TestValidateReturn_NetPricedSaleUsesLineFigures(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		// list 100 + 50, 20 discount spread 13.34/6.67; 10% tax on p1 only.
		"subtotal": 150.0, "discount": 20.01, "tax": 8.66, "total": 138.65,
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 43.33, "line_total": 86.66, "tax_total": 8.66, "discount_total": 13.34},
			map[string]any{"product_id": "p2", "quantity": 1.0, "unit_price": 43.33, "line_total": 43.33, "tax_total": 0.0, "discount_total": 6.67},
		},
	})
	e := testReturnEngine(repo)
	out := validateOne(t, e, adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p2", Quantity: 1}},
	})
	if !out.Valid || out.NetRefund != 43.33 || out.TaxRefund != 0 {
		t.Fatalf("exempt line: %+v", out)
	}
	out = validateOne(t, e, adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if !out.Valid || out.Subtotal != 43.33 || out.TaxRefund != 4.33 || out.NetRefund != 47.66 {
		t.Fatalf("taxed line: %+v", out)
	}
}

func TestValidateReturn_ItemsAddUpToTotals(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"subtotal":   30.0, "discount": 1.0, "tax": 2.9, "total": 31.9,
		"items": []any{
			map[string]any{"product_id": "p1", "quantity": 3.0, "unit_price": 3.3333, "line_total": 10.0},
			map[string]any{"product_id": "p2", "quantity": 7.0, "unit_price": 2.8571, "line_total": 20.0},
		},
	})
	out := validateOne(t, testReturnEngine(repo), adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", RestockingFeePercent: 15,
		Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 2}, {ProductID: "p2", Quantity: 5}},
	})
	if !out.Valid {
		t.Fatal(out.Reason)
	}
	var net, sub, tax, fee float64
	for _, it := range out.Items {
		if math.Abs(it.Subtotal+it.Tax-it.NetRefund) > 1e-9 {
			t.Fatalf("line does not add up: %+v", it)
		}
		net += it.NetRefund
		sub += it.Subtotal
		tax += it.Tax
		fee += it.RestockingFee
	}
	if money.Round(net, 2) != out.NetRefund || money.Round(sub, 2) != out.Subtotal || money.Round(tax, 2) != out.TaxRefund || money.Round(fee, 2) != out.TotalRestockingFee {
		t.Fatalf("totals are not the sum of the lines: %+v", out)
	}
	if out.RestockingFeePercent != 15 {
		t.Fatalf("fee pct %v", out.RestockingFeePercent)
	}
}

// Prior returns written by the POS dialogs carry quantity_returned (not
// quantity); they must count against what is left to return.
func TestValidateReturn_PriorReturnsCountQuantityReturned(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "partially_refunded",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 2.0, "unit_price": 10.0, "line_total": 20.0}},
	})
	repo.Seed("Return", map[string]any{
		"id": "r1", "tenant_id": "t1", "company_id": "c1", "sale_id": "s1", "status": "Completed",
		"items": []any{map[string]any{"product_id": "p1", "quantity_returned": 2.0}},
	})
	out := validateOne(t, testReturnEngine(repo), adminReturnCtx(), plugincaps.ValidateReturnRequest{
		SaleID: "s1", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if out.Valid || out.ReasonCode != plugincaps.ReturnRefusalInvalidItems {
		t.Fatalf("over-return accepted: %+v", out)
	}
}

// feePolicy is published return-policy logic that allows returns at a
// restocking fee.
type feePolicy struct {
	plugincaps.SalesPolicyPort
	fee float64
}

func (p feePolicy) EvaluateReturnPolicy(context.Context, int, string, int, float64) plugincaps.ReturnPolicyResult {
	return plugincaps.ReturnPolicyResult{Allowed: true, RestockingFeePct: p.fee, UsedLogic: true}
}

// A client can raise the policy restocking fee but not lower it on its own.
func TestValidateReturn_RestockingFeeCannotBeWaivedByClient(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0, "line_total": 100.0}},
	})
	crudPort := crud.NewCRUDPort(repo)
	deny := denyApprovalsAuthz{authztest.RealAuthorizationPort()}
	e := NewReturnEngine(feePolicy{fee: 15}, crudSalesLookup{repo: crudPort}, deny)
	for _, tc := range []struct {
		requested float64
		want      float64
	}{{0, 15}, {0.01, 15}, {20, 20}} {
		out := validateOne(t, e, adminReturnCtx(), plugincaps.ValidateReturnRequest{
			SaleID: "s1", RestockingFeePercent: tc.requested,
			Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		})
		if !out.Valid || out.RestockingFeePercent != tc.want {
			t.Fatalf("requested %v: got %+v", tc.requested, out)
		}
	}
	allow := NewReturnEngine(feePolicy{fee: 15}, crudSalesLookup{repo: crudPort}, approverAuthz{authztest.RealAuthorizationPort()})
	ctx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr-1", Role: "admin", BaseRoleType: "tenant_admin"})
	if out := validateOne(t, allow, ctx, plugincaps.ValidateReturnRequest{
		SaleID: "s1", RestockingFeePercent: 5, Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	}); out.RestockingFeePercent != 5 {
		t.Fatalf("a manager may lower the fee: %+v", out)
	}
}

// A fee somebody typed is what is kept: lowering the store's fee, to nothing
// too, is for those who may approve, and anyone else is told so.
func TestValidateReturn_AnExplicitFeeIsKeptOrRefused(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "s1", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 100.0, "line_total": 100.0}},
	})
	lookup := crudSalesLookup{repo: crud.NewCRUDPort(repo)}
	manager := NewReturnEngine(feePolicy{fee: 15}, lookup, approverAuthz{authztest.RealAuthorizationPort()})
	cashier := NewReturnEngine(feePolicy{fee: 15}, lookup, denyApprovalsAuthz{authztest.RealAuthorizationPort()})
	managerCtx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "mgr-1", Role: "admin", BaseRoleType: "tenant_admin"})
	ask := func(fee float64) plugincaps.ValidateReturnRequest {
		return plugincaps.ValidateReturnRequest{
			SaleID: "s1", RestockingFeePercent: fee, RestockingFeeGiven: true,
			Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		}
	}
	for _, fee := range []float64{0, 5, 15, 20} {
		if out := validateOne(t, manager, managerCtx, ask(fee)); !out.Valid || out.RestockingFeePercent != fee || out.NetRefund != 100-fee {
			t.Fatalf("a manager asked for %v%%: %+v", fee, out)
		}
	}
	for _, fee := range []float64{15, 20} {
		if out := validateOne(t, cashier, adminReturnCtx(), ask(fee)); !out.Valid || out.RestockingFeePercent != fee {
			t.Fatalf("a cashier asked for %v%%: %+v", fee, out)
		}
	}
	for _, fee := range []float64{0, 5} {
		if _, err := cashier.ValidateReturn(adminReturnCtx(), ask(fee)); err == nil || !strings.Contains(err.Error(), "15%") || !strings.Contains(err.Error(), "manager") {
			t.Fatalf("a cashier lowered the fee to %v%%: %v", fee, err)
		}
	}
}

type denyApprovalsAuthz struct{ plugincaps.AuthorizationPort }

func (denyApprovalsAuthz) Authorize(context.Context, plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: false}
}

// The window is enforced; an approved override without requested days waives
// it for that sale, once, and the refusal carries a machine-readable code.
func TestValidateReturn_WindowOverrideWaivesWindow(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "old", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().AddDate(0, 0, -400).UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
	})
	crudPort := crud.NewCRUDPort(repo)
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crudPort}, approverAuthz{authztest.RealAuthorizationPort()})
	req := plugincaps.ValidateReturnRequest{SaleID: "old", Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}}
	out := validateOne(t, e, adminReturnCtx(), req)
	if out.Valid || out.ReasonCode != plugincaps.ReturnRefusalWindowExpired || out.ReturnWindowDays != possettings.Defaults.ReturnWindowDays {
		t.Fatalf("expired window accepted: %+v", out)
	}
	tok, err := approval.Issue("mgr-1", "t1", "c1", approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "old"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req.ApprovalToken = tok
	out = validateOne(t, e, adminReturnCtx(), req)
	if !out.Valid || out.WindowOverriddenBy != "mgr-1" {
		t.Fatalf("approved override refused: %+v", out)
	}
	out = validateOne(t, e, adminReturnCtx(), req)
	if out.Valid || !strings.Contains(out.Reason, "already been used") {
		t.Fatalf("override reused: %+v", out)
	}

	notApprover, err := approval.Issue("clerk", "t1", "c1", approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "old"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req.ApprovalToken = notApprover
	if out := validateOne(t, e, adminReturnCtx(), req); out.Valid || !strings.Contains(out.Reason, "does not allow") {
		t.Fatalf("approver without authority accepted: %+v", out)
	}
}

// S3-RET-3: returning a line one unit at a time refunds exactly its total.
func TestAllocateReturnItems_PartialReturnsAddUpToTheLine(t *testing.T) {
	lines := []returnOpenLine{{ProductID: "p1", Qty: 3, Remaining: 3, Net: 10, Tax: 1.4}}
	var net, tax float64
	for i := 0; i < 3; i++ {
		items, issues := allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}, lines, 0, 2)
		if len(issues) > 0 {
			t.Fatal(issues)
		}
		net += items[0].LineRefund
		tax += items[0].Tax
		lines[0].Remaining--
	}
	if money.Round(net, 2) != 10 || money.Round(tax, 2) != 1.4 {
		t.Fatalf("three single-unit returns refunded %v net and %v tax, want 10 and 1.4", net, tax)
	}
}

// A yen sale refunds whole yen: 1000 returned a third at a time is 333, 334
// and 333 (cumulative 333, 667, 1000).
// Two shirts at 180.00 tax included (net 315.79, tax 44.21): each one comes
// back at the 180.00 the customer paid, not 180.01 and 179.99.
func TestAllocateReturnItems_EachUnitRefundsWhatWasPaid(t *testing.T) {
	line := returnOpenLine{ProductID: "p1", Qty: 2, Remaining: 2, Net: 315.79, Tax: 44.21}
	first, issues := allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}, []returnOpenLine{line}, 0, 2)
	if len(issues) != 0 || len(first) != 1 {
		t.Fatalf("first return: %v %v", first, issues)
	}
	if first[0].NetRefund != 180 || first[0].LineRefund != 157.9 || first[0].Tax != 22.1 {
		t.Fatalf("first unit: net refund %v = %v + %v, want 180 = 157.9 + 22.1", first[0].NetRefund, first[0].LineRefund, first[0].Tax)
	}
	line.Remaining = 1
	second, issues := allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}, []returnOpenLine{line}, 0, 2)
	if len(issues) != 0 || len(second) != 1 {
		t.Fatalf("second return: %v %v", second, issues)
	}
	if second[0].NetRefund != 180 || second[0].LineRefund != 157.89 || second[0].Tax != 22.11 {
		t.Fatalf("second unit: net refund %v = %v + %v, want 180 = 157.89 + 22.11", second[0].NetRefund, second[0].LineRefund, second[0].Tax)
	}
}

func TestAllocateReturnItems_RoundsToTheSaleCurrency(t *testing.T) {
	lines := []returnOpenLine{{ProductID: "p1", Qty: 3, Remaining: 3, Net: 1000, Tax: 100}}
	var refunds []float64
	for i := 0; i < 3; i++ {
		items, issues := allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}}, lines, 0, 0)
		if len(issues) > 0 {
			t.Fatal(issues)
		}
		refunds = append(refunds, items[0].LineRefund)
		lines[0].Remaining--
	}
	if refunds[0] != 333 || refunds[1] != 334 || refunds[2] != 333 {
		t.Fatalf("yen refunds = %v, want 333, 334, 333", refunds)
	}
}

func TestAllocateReturnItems_RejectsInvalidQuantityWithoutConsumingStock(t *testing.T) {
	for _, tc := range []struct {
		name     string
		quantity float64
	}{
		{name: "NaN", quantity: math.NaN()},
		{name: "positive infinity", quantity: math.Inf(1)},
		{name: "negative infinity", quantity: math.Inf(-1)},
		{name: "zero", quantity: 0},
		{name: "negative", quantity: -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := []returnOpenLine{{ProductID: "p1", Qty: 1, Remaining: 1, Net: 10, Tax: 1.4}}
			requested := []plugincaps.ReturnItemItem{
				{ProductID: "p1", Quantity: tc.quantity},
				{ProductID: "p1", Quantity: 1},
			}
			items, issues := allocateReturnItems(requested, lines, 0, 2)
			if len(issues) != 1 || len(items) != 1 {
				t.Fatalf("invalid quantity should refuse one item and preserve the valid line: items=%+v issues=%v", items, issues)
			}
			if items[0].RequestIndex != 1 || items[0].Quantity != 1 || items[0].NetRefund != 11.4 {
				t.Fatalf("valid line was changed by the refused quantity: %+v", items[0])
			}
			if estimate := estimateReturnPreTaxValue(requested[:1], lines, 2); estimate != 0 {
				t.Fatalf("invalid quantity changed the policy value: %v", estimate)
			}
			if estimate := estimateReturnPreTaxValue(requested, lines, 2); estimate != 10 {
				t.Fatalf("invalid quantity consumed the valid policy value: %v", estimate)
			}
		})
	}
}

func TestAllocateReturnItemsRejectsInfiniteUnitPrice(t *testing.T) {
	lines := []returnOpenLine{{ProductID: "p1", Qty: 1e-310, Remaining: 1e-310, Net: 1}}
	items, issues := allocateReturnItems([]plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1e-310}}, lines, 0, 2)
	if len(issues) == 0 || len(items) != 0 {
		t.Fatalf("unrepresentable unit price was accepted: items=%+v issues=%v", items, issues)
	}
}
