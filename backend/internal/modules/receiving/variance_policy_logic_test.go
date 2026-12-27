package receiving

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubVarianceRunner struct {
	out    map[string]any
	inputs []map[string]any
	// source is the tier the rule comes from, the company's own when empty.
	source string
}

func (s *stubVarianceRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != receivingVariancePolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, input)
	if s.out == nil {
		return nil, errors.New("no row matches")
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": cmp.Or(s.source, "company"), "revision": 1}}, nil
}
func (*stubVarianceRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubVarianceRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

type varianceAuthStub struct {
	plugincaps.AuthorizationPort
	allowApprove bool
}

func (a varianceAuthStub) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	if req.Resource == "purchaseorder" && req.Action == plugincaps.ActionApprove {
		return plugincaps.AuthorizeResult{Allowed: a.allowApprove}
	}
	return plugincaps.AuthorizeResult{Allowed: true}
}

func (a varianceAuthStub) CheckPermission(ctx context.Context, resource, action string) error {
	if res := a.Authorize(ctx, plugincaps.AuthorizeRequest{Resource: resource, Action: action}); !res.Allowed {
		return apperr.Forbidden("permission denied")
	}
	return nil
}

func (a varianceAuthStub) CheckPermissionWithLimits(context.Context, string, string) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}

func (a varianceAuthStub) RoleLimitsForUser(context.Context, plugincaps.AuthorizeRequest) (plugincaps.RoleLimits, error) {
	return plugincaps.RoleLimits{}, nil
}

func useVarianceRule(t *testing.T, out map[string]any) *stubVarianceRunner {
	t.Helper()
	exec := &stubVarianceRunner{out: out}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	return exec
}

func TestCheckReceivingVariancePolicy(t *testing.T) {
	exec := useVarianceRule(t, map[string]any{"allowed": false, "action": "reject", "reason": "excessive_overage"})
	poLines := []orderLine{{ID: "l1", Ordered: 100, Received: 0, UnitCost: 10}}
	overLines := []receiptLine{{PurchaseOrderLineID: "l1", Quantity: 140}}
	check := func(ctx context.Context, auth plugincaps.AuthorizationPort, lines []receiptLine) ([]string, error) {
		return checkReceivingVariancePolicy(ctx, auth, lines, poLines, 50, nil)
	}
	if _, err := check(context.Background(), nil, overLines); err == nil || !strings.Contains(err.Error(), "excessive overage") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if want := []map[string]any{{
		"ordered_qty": 100.0, "received_qty": 140.0, "variance_pct": 40.0, "signed_variance_pct": 40.0, "unit_cost": 10.0,
	}}; !reflect.DeepEqual(exec.inputs, want) {
		t.Fatalf("asked with %+v, want %+v", exec.inputs, want)
	}

	exec.out = map[string]any{"allowed": true, "action": "require_approval", "reason": "variance_over_25_pct"}
	clerkCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "warehouse_clerk"})
	clerk, approver := varianceAuthStub{allowApprove: false}, varianceAuthStub{allowApprove: true}
	if _, err := check(clerkCtx, clerk, overLines); apperr.ToCode(err) != apperr.CodeForbidden || !strings.Contains(err.Error(), "overage requires approval") || !strings.Contains(err.Error(), "someone who may approve purchase orders") {
		t.Fatalf("expected forbidden for clerk without purchaseorder:approve, got %v", err)
	}
	// Supervisor with purchaseorder:approve can accept an overage and gets an override warning.
	warnings, err := check(clerkCtx, approver, overLines)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "overage approved under receiving policy") {
		t.Fatalf("approved overage = (%v, %v)", warnings, err)
	}

	// A short delivery the company's own rule wants approved is an approver's to
	// receive. The platform's rule only flags it.
	underLines := []receiptLine{{PurchaseOrderLineID: "l1", Quantity: 20}}
	exec.inputs = nil
	if _, err := check(clerkCtx, clerk, underLines); apperr.ToCode(err) != apperr.CodeForbidden || !strings.Contains(err.Error(), "short delivery requires approval") {
		t.Fatalf("short delivery received by a clerk: err = %v, want forbidden", err)
	}
	if in := exec.inputs[0]; in["variance_pct"] != 80.0 || in["signed_variance_pct"] != -80.0 {
		t.Fatalf("asked with %+v, want 80 without its sign and -80 with it", in)
	}
	if warnings, err := check(clerkCtx, approver, underLines); err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "short delivery approved under receiving policy") {
		t.Fatalf("short delivery received by an approver = (%v, %v)", warnings, err)
	}
	exec.source = "platform"
	if warnings, err := check(clerkCtx, clerk, underLines); err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "flagged for supervisor review (variance over 25 pct)") {
		t.Fatalf("short delivery under the platform's rule = (%v, %v), want review warning", warnings, err)
	}
	exec.source = ""

	exec.out = map[string]any{"allowed": true, "action": "warn", "reason": "variance_over_5_pct"}
	warnings, err = check(context.Background(), nil, overLines)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "variance over 5 pct") {
		t.Fatalf("warn = (%v, %v)", warnings, err)
	}

	exec.out = map[string]any{"allowed": true, "action": "accept"}
	if warnings, err := check(context.Background(), nil, overLines); err != nil || len(warnings) != 0 {
		t.Fatalf("accept = (%v, %v)", warnings, err)
	}
}

// The over-receipt setting is 0 here: more than the order goes in only when the
// company's own rule lets it, up to twice the order.
func TestReceivePurchaseOrder_OwnVarianceRuleComesBeforeTheSetting(t *testing.T) {
	accept := map[string]any{"allowed": true, "action": "accept"}
	for name, tc := range map[string]struct {
		out      map[string]any
		source   string
		quantity float64
		says     string
	}{
		"accepted":                    {out: accept, quantity: 14},
		"accepted up to twice":        {out: accept, quantity: 20},
		"above twice the order":       {out: accept, quantity: 20.5, says: "exceeds the 10 still open"},
		"rejected":                    {out: map[string]any{"allowed": true, "action": "reject", "reason": "send_it_back"}, quantity: 14, says: "send it back"},
		"the platform's rule accepts": {out: accept, source: "platform", quantity: 14, says: "exceeds the 10 still open"},
		"no answer":                   {quantity: 14, says: "exceeds the 10 still open"},
	} {
		t.Run(name, func(t *testing.T) {
			useVarianceRule(t, tc.out).source = tc.source
			f := newReceivingFixture("approved")
			out, err := f.port.ReceivePurchaseOrder(f.ctx, receivingtypes.ReceivePurchaseOrderRequest{
				PurchaseOrderID: "po-1", ReceiptID: "r-1", WarehouseID: "wh-1",
				Lines: []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l-1", Quantity: tc.quantity}},
			})
			if tc.says != "" {
				if err == nil || !strings.Contains(err.Error(), tc.says) || f.inv.calls != 0 {
					t.Fatalf("err = %v with %d stock moves, want %q and none", err, f.inv.calls, tc.says)
				}
				return
			}
			if err != nil || f.inv.calls == 0 {
				t.Fatalf("receive = %+v, %v with %d stock moves", out, err, f.inv.calls)
			}
		})
	}
}

func TestReceivePurchaseOrder_VariancePolicyEndToEnd(t *testing.T) {
	exec := useVarianceRule(t, map[string]any{"allowed": true, "action": "require_approval", "reason": "variance_over_25_pct"})
	f := newReceivingFixture("approved")
	f.repo.Seed("SystemSetting", map[string]any{
		"id": "pur-over", "tenant_id": "t1", "company_id": "c1",
		"category": "purchasing", "setting_key": "over_receipt_pct", "setting_value": "50",
	})
	f.port.auth = varianceAuthStub{allowApprove: false}
	req := receivingtypes.ReceivePurchaseOrderRequest{
		PurchaseOrderID: "po-1", ReceiptID: "r-over-1", WarehouseID: "wh-1",
		Lines: []receivingtypes.ReceivePurchaseOrderLine{{PurchaseOrderLineID: "l-1", Quantity: 14}},
	}
	if _, err := f.port.ReceivePurchaseOrder(f.ctx, req); apperr.ToCode(err) != apperr.CodeForbidden || f.inv.calls != 0 {
		t.Fatalf("expected forbidden before stock move, calls=%d", f.inv.calls)
	}

	exec.out = map[string]any{"allowed": true, "action": "warn", "reason": "variance_over_5_pct"}
	req.ReceiptID = "r-warn-1"
	req.Lines[0].Quantity = 11
	out, err := f.port.ReceivePurchaseOrder(f.ctx, req)
	if err != nil {
		t.Fatalf("ReceivePurchaseOrder warn: %v", err)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "variance over 5 pct") {
		t.Fatalf("out.Warnings = %v", out.Warnings)
	}
}
