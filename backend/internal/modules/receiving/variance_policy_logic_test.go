package receiving

import (
	"context"
	"strings"
	"testing"

	receivingtypes "github.com/LinearBits/linear-erp/internal/modules/receiving/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubVarianceRunner struct{ out map[string]any }

func (s *stubVarianceRunner) Execute(_ context.Context, key string, _ map[string]any, _ string) (*runner.Result, error) {
	if key != receivingVariancePolicyLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{Output: s.out, Trace: map[string]any{"source": "company", "revision": 1}}, nil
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

func TestCheckReceivingVariancePolicy(t *testing.T) {
	exec := &stubVarianceRunner{out: map[string]any{"allowed": false, "action": "reject", "reason": "excessive_overage"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	poLines := []orderLine{{ID: "l1", Ordered: 100, Received: 0, UnitCost: 10}}
	overLines := []receiptLine{{PurchaseOrderLineID: "l1", Quantity: 140}}
	if _, err := checkReceivingVariancePolicy(context.Background(), nil, overLines, poLines); err == nil || !strings.Contains(err.Error(), "excessive overage") {
		t.Fatalf("expected refusal, got %v", err)
	}

	exec.out = map[string]any{"allowed": true, "action": "require_approval", "reason": "variance_over_25_pct"}
	clerkCtx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", Role: "warehouse_clerk"})
	if _, err := checkReceivingVariancePolicy(clerkCtx, varianceAuthStub{allowApprove: false}, overLines, poLines); apperr.ToCode(err) != apperr.CodeForbidden {
		t.Fatalf("expected forbidden for clerk without purchaseorder:approve, got %v", err)
	}

	// Under-receipt partial delivery is not blocked by require_approval; it surfaces a warning instead.
	underLines := []receiptLine{{PurchaseOrderLineID: "l1", Quantity: 20}}
	warnings, err := checkReceivingVariancePolicy(clerkCtx, varianceAuthStub{allowApprove: false}, underLines, poLines)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "variance over 25 pct") {
		t.Fatalf("under-receipt require_approval = (%v, %v), want review warning", warnings, err)
	}

	// Supervisor with purchaseorder:approve can accept an overage and gets an override warning.
	warnings, err = checkReceivingVariancePolicy(clerkCtx, varianceAuthStub{allowApprove: true}, overLines, poLines)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "approved under receiving policy") {
		t.Fatalf("approved overage = (%v, %v)", warnings, err)
	}

	exec.out = map[string]any{"allowed": true, "action": "warn", "reason": "variance_over_5_pct"}
	warnings, err = checkReceivingVariancePolicy(context.Background(), nil, overLines, poLines)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "variance over 5 pct") {
		t.Fatalf("warn = (%v, %v)", warnings, err)
	}

	exec.out = map[string]any{"allowed": true, "action": "accept"}
	if warnings, err := checkReceivingVariancePolicy(context.Background(), nil, overLines, poLines); err != nil || len(warnings) != 0 {
		t.Fatalf("accept = (%v, %v)", warnings, err)
	}
}

func TestReceivePurchaseOrder_VariancePolicyEndToEnd(t *testing.T) {
	exec := &stubVarianceRunner{out: map[string]any{"allowed": true, "action": "require_approval", "reason": "variance_over_25_pct"}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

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
