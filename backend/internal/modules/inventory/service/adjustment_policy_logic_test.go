package service

import (
	"cmp"
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/inventory/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/approvalchain"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/route"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

type stubAdjPolicyRunner struct {
	fn     func(map[string]any) map[string]any
	inputs []map[string]any
	// source is the tier the rule comes from, the company's own when empty.
	source string
}

func (s *stubAdjPolicyRunner) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != inventoryAdjustmentPolicyLogicKey {
		return &runner.Result{}, nil
	}
	s.inputs = append(s.inputs, input)
	return &runner.Result{Output: s.fn(input), Trace: map[string]any{"source": cmp.Or(s.source, "company"), "revision": 1}}, nil
}
func (*stubAdjPolicyRunner) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*stubAdjPolicyRunner) IsPublished(context.Context, string) (bool, error) { return true, nil }

// useAdjustmentRule publishes a rule of the company's own.
func useAdjustmentRule(t *testing.T, decide func(map[string]any) map[string]any) *stubAdjPolicyRunner {
	t.Helper()
	exec := &stubAdjPolicyRunner{fn: decide}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })
	return exec
}

func TestEvaluateStockAdjustmentPolicy(t *testing.T) {
	exec := useAdjustmentRule(t, func(map[string]any) map[string]any {
		return map[string]any{"allowed": false, "reason": "write_off_blocked"}
	})
	if _, err := evaluateStockAdjustmentPolicy(context.Background(), stockChange{quantity: -50, reason: "write_off", roleLimit: 10}); err == nil || !strings.Contains(err.Error(), "write off blocked") {
		t.Fatalf("expected refusal error, got %v", err)
	}

	exec.fn = func(map[string]any) map[string]any {
		return map[string]any{"allowed": true, "requires_approval": true, "max_qty": 5.0, "reason": "over_five"}
	}
	exec.inputs = nil
	ctx, decisions := logicinvoke.WithDecisions(context.Background())
	out, err := evaluateStockAdjustmentPolicy(ctx, stockChange{
		quantity: -12, valueAtCost: 240, adjustmentType: "damaged", reason: "shrinkage", requesterRole: "clerk", roleLimit: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := (stockAdjustmentPolicyResult{usedLogic: true, own: true, requiresApproval: true, maxQty: 5, reason: "over five"}); out != want {
		t.Fatalf("outcome = %+v, want %+v", out, want)
	}
	if want := []map[string]any{{
		"quantity_delta": 12.0, "quantity_change": -12.0, "adjustment_type": "damaged", "value_at_cost": 240.0,
		"reason": "shrinkage", "requester_role": "clerk", "role_limit": 10.0,
	}}; !reflect.DeepEqual(exec.inputs, want) {
		t.Fatalf("asked with %+v, want %+v", exec.inputs, want)
	}
	if list := decisions.List(); len(list) != 1 || list[0].Outcome != "manager_required" {
		t.Fatalf("unexpected recorded decisions: %+v", list)
	}
}

// max_qty is the most that goes through without approval. 0 lets nothing
// through, unless the rule only hands back the limit of a role that has none.
func TestEvaluateStockAdjustmentPolicyMaxQty(t *testing.T) {
	platformCopy := func(in map[string]any) map[string]any {
		return map[string]any{"allowed": true, "requires_approval": false, "max_qty": in["role_limit"]}
	}
	answers := func(maxQty any) func(map[string]any) map[string]any {
		return func(map[string]any) map[string]any { return map[string]any{"allowed": true, "max_qty": maxQty} }
	}
	for name, tc := range map[string]struct {
		rule      func(map[string]any) map[string]any
		source    string
		quantity  float64
		roleLimit int
		needs     bool
	}{
		"nothing without approval":                   {rule: answers(0.0), quantity: -1, needs: true},
		"nothing, whatever the role's limit is":      {rule: answers(0.0), quantity: 1, roleLimit: 100, needs: true},
		"half a unit":                                {rule: answers(0.5), quantity: -0.75, needs: true},
		"within half a unit":                         {rule: answers(0.5), quantity: -0.25},
		"above the role's limit, but not the rule's": {rule: answers(20.0), quantity: 15, roleLimit: 10},
		"left empty, within the role's limit":        {rule: answers(nil), quantity: 10, roleLimit: 10},
		"left empty, above the role's limit":         {rule: answers(nil), quantity: 11, roleLimit: 10, needs: true},
		"left blank, no role limit":                  {rule: answers(""), quantity: 1000},
		"the limit of a role without one":            {rule: platformCopy, quantity: -1000},
		"the limit of a role with one":               {rule: platformCopy, quantity: -11, roleLimit: 10, needs: true},
		"the platform's own rule":                    {rule: answers(0.0), source: "platform", quantity: 1000},
	} {
		t.Run(name, func(t *testing.T) {
			exec := useAdjustmentRule(t, tc.rule)
			exec.source = tc.source
			ctx, decisions := logicinvoke.WithDecisions(context.Background())
			out, err := evaluateStockAdjustmentPolicy(ctx, stockChange{quantity: tc.quantity, roleLimit: tc.roleLimit})
			if err != nil {
				t.Fatal(err)
			}
			if got := out.needsApproval(tc.quantity); got != tc.needs {
				t.Fatalf("needs approval = %v (%+v), want %v", got, out, tc.needs)
			}
			if list := decisions.List(); len(list) > 1 {
				t.Fatalf("recorded %d decisions for one change: %+v", len(list), list)
			}
		})
	}
}

func TestAdjustStock_UsesProductCostForPolicyValueAtCost(t *testing.T) {
	exec := useAdjustmentRule(t, func(in map[string]any) map[string]any {
		val, _ := in["value_at_cost"].(float64)
		return map[string]any{"allowed": true, "requires_approval": val >= 10, "max_qty": 50.0, "reason": "worth_10_or_more"}
	})
	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 50}})
	req := types.AdjustStockRequest{
		ID:             "adj-cost-1",
		ProductID:      "p1",
		WarehouseID:    "w1",
		AdjustmentType: "write_off",
		Quantity:       4, // 4 * 2.5 = 10.0 value_at_cost
		Reason:         "damaged",
	}
	out, err := svc.AdjustStock(adjustmentCtx("u1"), req)
	if err != nil {
		t.Fatalf("AdjustStock: %v", err)
	}
	if out.Status != stockAdjustmentPendingApproval || out.ApprovalNote != "worth 10 or more" {
		t.Fatalf("answer = %+v, want it pending with the rule's reason (value_at_cost=10 should require approval)", out)
	}
	if len(exec.inputs) != 1 || exec.inputs[0]["value_at_cost"] != 10.0 || exec.inputs[0]["quantity_change"] != -4.0 || exec.inputs[0]["adjustment_type"] != "write_off" {
		t.Fatalf("policy inputs = %+v, want value_at_cost=10, quantity_change=-4 and the type", exec.inputs)
	}
	row, err := repo.Get(adjustmentCtx("u1"), "StockAdjustment", "adj-cost-1")
	if err != nil {
		t.Fatal(err)
	}
	if dec := logicinvoke.DecisionsFromPayload(row["raw_payload"]); len(dec) != 1 || dec[0].Key != inventoryAdjustmentPolicyLogicKey {
		t.Fatalf("raw_payload decisions = %+v", dec)
	}
	request := onlyApprovalRequest(t, repo, "StockAdjustment", "adj-cost-1")
	if payload, _ := conv.JSONObject(request["raw_payload"]); payload["reference"] != "ADJ-000001: worth 10 or more" {
		t.Fatalf("the approvers read %v, want the number and the rule's reason", payload["reference"])
	}
	again, err := svc.AdjustStock(adjustmentCtx("u1"), req)
	if err != nil || again.ApprovalNote != out.ApprovalNote {
		t.Fatalf("sent again = %+v, %v, want the same answer", again, err)
	}
}

func onlyApprovalRequest(t *testing.T, repo *testutil.MockEntityRepository, entity, id string) map[string]any {
	t.Helper()
	rows, _, err := repo.List(context.Background(), approvalchain.RequestEntity, map[string]any{"entity_id": id}, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("%s %s has %d approval requests, want 1", entity, id, len(rows))
	}
	return rows[0]
}

// countedShortTen is a completed count of product p1: 50 in the books, 40 on
// the shelf, counted by counter.
func countedShortTen(t *testing.T, repo *testutil.MockEntityRepository, counter string) map[string]any {
	t.Helper()
	count := map[string]any{
		"id": "sc-policy-1", "tenant_id": "t1", "company_id": "c1",
		"warehouse_id": "w1", "count_number": "SC-1", "status": "completed", "counted_by": counter,
	}
	repo.Seed("StockCount", count)
	repo.Seed("StockCountItem", map[string]any{
		"id": "sci-1", "tenant_id": "t1", "company_id": "c1", "stock_count_id": "sc-policy-1", "counted_by": counter,
		"product_id": "p1", "expected_quantity": 50.0, "counted_quantity": 40.0, "variance": -10.0,
	})
	return count
}

func countScope(t *testing.T, userID, role string) (context.Context, tenant.ResolvedScope) {
	t.Helper()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: userID, Role: role})
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return ctx, resolved
}

func TestSubmittedStockCountFollowsAdjustmentPolicy(t *testing.T) {
	exec := useAdjustmentRule(t, func(map[string]any) map[string]any {
		return map[string]any{"allowed": false, "reason": "variance_blocked"}
	})
	svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
	count := countedShortTen(t, repo, "counter")
	ctx, resolved := countScope(t, "counter", "inventory_staff")
	if _, _, err := svc.submitStockCount(ctx, resolved, nil, count); err == nil || !strings.Contains(err.Error(), "variance blocked") {
		t.Fatalf("expected policy refusal on submitStockCount, got %v", err)
	}

	exec.fn = func(in map[string]any) map[string]any {
		return map[string]any{"allowed": true, "requires_approval": in["quantity_change"].(float64) < 0, "reason": "goods_are_missing"}
	}
	exec.inputs = nil
	asked, approved, err := svc.submitStockCount(ctx, resolved, nil, count)
	if err != nil || approved || asked != (policyApproval{needed: true, reason: "goods are missing"}) {
		t.Fatalf("submitStockCount = %+v, %v, %v, want it to need approval", asked, approved, err)
	}
	if want := []map[string]any{{
		"quantity_delta": 10.0, "quantity_change": -10.0, "adjustment_type": "stock_count", "value_at_cost": 25.0,
		"reason": "stock_count", "requester_role": "inventory_staff", "role_limit": 0.0,
	}}; !reflect.DeepEqual(exec.inputs, want) {
		t.Fatalf("count policy inputs = %+v, want %+v", exec.inputs, want)
	}
	row, err := repo.Get(ctx, "StockCount", "sc-policy-1")
	if err != nil {
		t.Fatal(err)
	}
	if dec := logicinvoke.DecisionsFromPayload(row["raw_payload"]); len(dec) != 1 || dec[0].Key != inventoryAdjustmentPolicyLogicKey {
		t.Fatalf("StockCount raw_payload decisions = %+v", dec)
	}
	request := onlyApprovalRequest(t, repo, "StockCount", "sc-policy-1")
	payload, _ := conv.JSONObject(request["raw_payload"])
	if payload["reference"] != "Stock count SC-1: goods are missing" || payload["amount"] != 25.0 {
		t.Fatalf("the approvers read %v worth %v", payload["reference"], payload["amount"])
	}

	manager, _ := countScope(t, "boss", "manager")
	if _, err := svc.ApproveStockCount(manager, types.ApproveStockCountRequest{StockCountID: "sc-policy-1"}); apperr.ToCode(err) != apperr.CodeConflict {
		t.Fatalf("approving past the request: err = %v, want a conflict", err)
	}
	if err := svc.applyStockCountChainOutcome(manager, "sc-policy-1", approvalchain.StatusApproved, ""); err != nil {
		t.Fatalf("the approvers' decision: %v", err)
	}
	if got := onHand(t, repo, "sl-1"); got != 40 {
		t.Fatalf("on hand = %v, want the counted 40", got)
	}
}

// A count can be finished before the rule asks for its approval, or the rule can
// ask for it because of who approves.
func TestApproveStockCountFollowsAdjustmentPolicy(t *testing.T) {
	limited := plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 50}
	for name, tc := range map[string]struct {
		rule       func(map[string]any) map[string]any
		source     string
		user, role string
		want       string
		code       apperr.Code
	}{
		"within the rule's quantity": {
			rule: func(map[string]any) map[string]any { return map[string]any{"allowed": true, "max_qty": 20.0} },
			user: "clerk", role: "inventory_staff", want: "approved",
		},
		"above the rule's quantity": {
			rule: func(map[string]any) map[string]any { return map[string]any{"allowed": true, "max_qty": 5.0} },
			user: "clerk", role: "inventory_staff", want: "pending_approval",
		},
		"wants approval": {
			rule: func(map[string]any) map[string]any { return map[string]any{"allowed": true, "requires_approval": true} },
			user: "clerk", role: "inventory_staff", want: "pending_approval",
		},
		"wants approval, given by an approver": {
			rule: func(map[string]any) map[string]any { return map[string]any{"allowed": true, "requires_approval": true} },
			user: "boss", role: "manager", want: "approved",
		},
		"wants approval, from an approver who counted": {
			rule: func(map[string]any) map[string]any { return map[string]any{"allowed": true, "requires_approval": true} },
			user: "counter", role: "manager", want: "pending_approval",
		},
		"the platform's rule holds the approver to their limit": {
			rule:   func(map[string]any) map[string]any { return map[string]any{"allowed": true, "max_qty": 5.0} },
			source: "platform", user: "clerk", role: "inventory_staff", code: apperr.CodeForbidden,
		},
	} {
		t.Run(name, func(t *testing.T) {
			useAdjustmentRule(t, tc.rule).source = tc.source
			svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: limited})
			countedShortTen(t, repo, "counter")
			ctx, _ := countScope(t, tc.user, tc.role)
			out, err := svc.ApproveStockCount(ctx, types.ApproveStockCountRequest{StockCountID: "sc-policy-1"})
			if tc.code != "" {
				if apperr.ToCode(err) != tc.code {
					t.Fatalf("err = %v, want %v", err, tc.code)
				}
				return
			}
			if err != nil || out.Status != tc.want {
				t.Fatalf("answer = %+v, %v, want %s", out, err, tc.want)
			}
			stock, status := 40.0, "approved"
			if tc.want == "pending_approval" {
				stock, status = 50, "completed"
				onlyApprovalRequest(t, repo, "StockCount", "sc-policy-1")
				if out.ApprovalNote == "" {
					t.Fatal("the answer does not say why the count waits")
				}
			}
			row, err := repo.Get(ctx, "StockCount", "sc-policy-1")
			if err != nil || row["status"] != status || onHand(t, repo, "sl-1") != stock {
				t.Fatalf("count is %v with %v on hand (%v), want %s and %v", row["status"], onHand(t, repo, "sl-1"), err, status, stock)
			}
		})
	}
}

// approvalRuleForCounts is an approval rule of the company's own: it asks nobody
// about small differences and the manager about the others.
type approvalRuleForCounts struct {
	runner.Executor
	names []string
	most  float64
}

func (e approvalRuleForCounts) OwnTexts(context.Context, string) ([]string, error) {
	return e.names, nil
}

func (e approvalRuleForCounts) Execute(_ context.Context, key string, input map[string]any, _ string) (*runner.Result, error) {
	if key != route.ApprovalRouteLogicKey {
		return &runner.Result{}, nil
	}
	return &runner.Result{
		Output: map[string]any{"auto_approve": input["amount"].(float64) <= e.most, "primary_approver_role": "manager"},
		Trace:  map[string]any{"source": "company", "revision": 1},
	}, nil
}

// The company's own approval rule says who approves a stock count, once it names
// stock counts: as the count is handed in, and when somebody approves one from
// before the rule.
func TestStockCountFollowsTheApprovalRule(t *testing.T) {
	approvalchain.SetRule(route.CompanyRule{})
	for name, tc := range map[string]struct {
		rule approvalRuleForCounts
		// chain is set when an approval chain covers stock counts too.
		chain bool
		// handedIn and approved are the status after each.
		handedIn, approved string
	}{
		"asks nobody":               {approvalRuleForCounts{names: []string{"stock_count"}, most: 25}, false, "approved", "approved"},
		"names the manager":         {approvalRuleForCounts{names: []string{"stock_count"}, most: 24}, false, "completed", "pending_approval"},
		"comes after a chain":       {approvalRuleForCounts{names: []string{"stock_count"}, most: 24}, true, "completed", "pending_approval"},
		"does not speak of a count": {approvalRuleForCounts{names: []string{"budget"}, most: 25}, false, "completed", "approved"},
	} {
		t.Run(name, func(t *testing.T) {
			runner.Register(tc.rule)
			t.Cleanup(func() { runner.Register(nil) })
			service := func() (*DefaultService, *testutil.MockEntityRepository) {
				svc, repo, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true}})
				if tc.chain {
					repo.Seed("ApprovalChain", map[string]any{
						"id": "chain-1", "tenant_id": "t1", "company_id": "c1", "name": "Counts", "record_type": "stock_count",
						"is_active": true, "stages": []any{map[string]any{
							"name": "Review", "approver": map[string]any{"type": "role", "role": "supervisor"}, "required_approvals": 1,
						}},
					})
				}
				return svc, repo
			}

			svc, repo := service()
			ctx, resolved := countScope(t, "counter", "inventory_staff")
			asked, approved, err := svc.submitStockCount(ctx, resolved, nil, countedShortTen(t, repo, "counter"))
			if err != nil {
				t.Fatal(err)
			}
			row, err := repo.Get(ctx, "StockCount", "sc-policy-1")
			if err != nil || row["status"] != tc.handedIn || approved != (tc.handedIn == "approved") {
				t.Fatalf("handed in, the count is %v (%v), %v", row["status"], approved, err)
			}
			waits := tc.approved == "pending_approval"
			said := waits && !tc.chain
			if (asked.note() != "") != said {
				t.Fatalf("the counter reads %q", asked.note())
			}
			if waits {
				onlyApprovalRequest(t, repo, "StockCount", "sc-policy-1")
			}
			if approved && (row["approved_by"] != countRuleApprover || onHand(t, repo, "sl-1") != 40) {
				t.Fatalf("approved by %v with %v on hand", row["approved_by"], onHand(t, repo, "sl-1"))
			}

			svc, repo = service()
			countedShortTen(t, repo, "counter")
			clerk, _ := countScope(t, "clerk", "inventory_staff")
			out, err := svc.ApproveStockCount(clerk, types.ApproveStockCountRequest{StockCountID: "sc-policy-1"})
			if err != nil || out.Status != tc.approved || (out.ApprovalNote != "") != said {
				t.Fatalf("approving one from before the rule = %+v, %v, want %s", out, err, tc.approved)
			}
			if waits {
				onlyApprovalRequest(t, repo, "StockCount", "sc-policy-1")
			}
		})
	}
}

// What a transfer arrives short of is written off, so the company's rule has a
// say in it. The platform's rule never had one.
func TestTransferLossFollowsAdjustmentPolicy(t *testing.T) {
	lost := []types.StockUpdateItem{{ProductID: "p1", WarehouseID: "w1", QuantityChange: -3, UnitCost: 2}}
	for name, tc := range map[string]struct {
		rule   map[string]any
		source string
		role   string
		code   apperr.Code
		says   string
	}{
		"goes through":            {rule: map[string]any{"allowed": true}, role: "inventory_staff"},
		"blocked":                 {rule: map[string]any{"allowed": false, "reason": "count_again"}, role: "manager", code: apperr.CodeValidation, says: "count again"},
		"blocked by nobody's own": {rule: map[string]any{"allowed": false}, source: "platform", role: "inventory_staff"},
		"needs an approver":       {rule: map[string]any{"allowed": true, "requires_approval": true, "reason": "lost_goods"}, role: "inventory_staff", code: apperr.CodeForbidden, says: "(lost goods). Ask a supervisor or company admin to receive this transfer."},
		"received by an approver": {rule: map[string]any{"allowed": true, "requires_approval": true}, role: "supervisor"},
	} {
		t.Run(name, func(t *testing.T) {
			exec := useAdjustmentRule(t, func(map[string]any) map[string]any { return tc.rule })
			exec.source = tc.source
			svc, _, _ := adjustmentTestService(t, adjustmentAuthPort{callerLimits: plugincaps.RoleLimits{CanAdjustStock: true, MaxStockAdjustment: 100}})
			ctx, resolved := countScope(t, "u1", tc.role)
			err := svc.checkTransferLossPolicy(ctx, resolved, "tr-1", lost)
			if tc.code == "" && err != nil {
				t.Fatalf("err = %v, want none", err)
			}
			if tc.code != "" && (apperr.ToCode(err) != tc.code || !strings.Contains(err.Error(), tc.says)) {
				t.Fatalf("err = %v, want %v saying %q", err, tc.code, tc.says)
			}
			if in := exec.inputs[0]; in["quantity_change"] != -3.0 || in["value_at_cost"] != 6.0 || in["adjustment_type"] != "transfer_loss" || in["role_limit"] != 100.0 {
				t.Fatalf("asked with %+v", in)
			}
		})
	}
}
