package service

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubStackLogicExecutor struct {
	result *runner.Result
	err    error
}

func (s *stubStackLogicExecutor) Execute(_ context.Context, _ string, _ map[string]any, _ string) (*runner.Result, error) {
	return s.result, s.err
}

func (s *stubStackLogicExecutor) HasTables(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func (s *stubStackLogicExecutor) IsPublished(_ context.Context, _ string) (bool, error) {
	return true, nil
}

func TestEvaluatePromotionStackPolicy_BlocksExclusiveStack(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubStackLogicExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"allowed":          false,
				"rejection_reason": "Exclusive promotion cannot stack with others",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	applied := []types.PromotionMatch{
		{PromotionID: "p1", Type: "buy_x_get_y", Discount: decimal.NewFromInt(10)},
		{PromotionID: "p2", Type: "percentage", Discount: decimal.NewFromInt(5)},
	}
	out := evaluatePromotionStackPolicy(ctx, 100, applied, promotionsCombinable)
	if out.Allowed {
		t.Fatal("expected stack to be blocked")
	}
}

func TestEvaluatePOSCheckoutValidate_RejectsCashShort(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubStackLogicExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"valid":            false,
				"rejection_reason": "Insufficient cash received",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	out := evaluatePOSCheckoutValidate(ctx, saleParams{
		Items:          []types.ProcessSaleItem{{ProductID: "p1", Quantity: 1}},
		Total:          decimal.NewFromInt(50),
		PaymentMethod:  "cash",
		AmountReceived: decimal.NewFromInt(40),
	}, plugincaps.CheckoutPayments{})
	if out.Valid {
		t.Fatal("expected checkout validation to fail")
	}
}

// Redeemed points and gift cards settle part of the total: the cash the
// checkout logic compares with what was received is the rest.
func TestCheckoutDueByPaymentMethod_LessGiftCardsAndPoints(t *testing.T) {
	p := saleParams{
		Total:          decimal.RequireFromString("91.2"),
		Currency:       "EGP",
		PaymentMethod:  "cash",
		PaymentDetails: []byte(`{"loyalty":{"discount":10,"points_redeemed":1000},"gift_card_redemptions":[{"card_id":"gc1","amount":20}]}`),
	}
	if got := checkoutDueByPaymentMethod(p); got != 61.2 {
		t.Fatalf("due = %v, want 61.2", got)
	}
	p.PaymentDetails = nil
	if got := checkoutDueByPaymentMethod(p); got != 91.2 {
		t.Fatalf("due without tenders = %v, want 91.2", got)
	}
}

func TestEvaluatePOSReturnPolicy_AppliesRestockingFee(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubStackLogicExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"allowed":            true,
				"restocking_fee_pct": 15.0,
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	out := evaluatePOSReturnPolicy(ctx, 20, "change_of_mind", 2, 0)
	if !out.UsedLogic || out.RestockingFeePct != 15 {
		t.Fatalf("unexpected policy: %+v", out)
	}
}

// A till does not stop because of a rule that cannot run or decides nothing:
// checkout's own checks, the return window and the void limits of Settings →
// POS count then.
func TestTillRulesThatDecideNothingLeaveItToTheSettings(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	t.Cleanup(func() { runner.Register(nil) })
	for name, rule := range map[string]*stubStackLogicExecutor{
		"answers nothing": {result: &runner.Result{Output: map[string]any{}}},
		"cannot run":      {err: errors.New("the table is broken")},
	} {
		t.Run(name, func(t *testing.T) {
			runner.Register(rule)
			sale := saleParams{
				Items: []types.ProcessSaleItem{{ProductID: "p1", Quantity: 1}}, Total: decimal.NewFromInt(50),
				PaymentMethod: "cash", AmountReceived: decimal.NewFromInt(50),
			}
			if out := evaluatePOSCheckoutValidate(ctx, sale, plugincaps.CheckoutPayments{}); !out.Valid || out.UsedLogic {
				t.Errorf("checkout = %+v, want the sale to go on", out)
			}
			if out := evaluatePOSReturnPolicy(ctx, 2, "defective", 1, 10); !out.Allowed || out.UsedLogic || out.RestockingFeePct != -1 {
				t.Errorf("return = %+v, want the settings to decide", out)
			}
			if out := EvaluatePOSOverringPolicy(ctx, 10, "cashier", "void"); out.RequiresManagerPin {
				t.Errorf("a small void = %+v, want it let through", out)
			}
			if out := EvaluatePOSOverringPolicy(ctx, 600, "cashier", "void"); !out.RequiresManagerPin {
				t.Errorf("a void over the limit = %+v, want a manager", out)
			}
		})
	}
}

func TestEvaluatePOSOverringPolicy_RequiresManagerPin(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubStackLogicExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"requires_manager_pin": true,
				"rejection_reason":     "Manager PIN required to void sales above 500",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	out := EvaluatePOSOverringPolicy(ctx, 600, "cashier", "void")
	if !out.RequiresManagerPin {
		t.Fatal("expected manager pin requirement")
	}
}

// A void or price override at a till is judged by the rule for the ERP role
// behind the session's PIN tier marker.
func TestEvaluatePOSOverringPolicy_TillCashierHitsTheCashierRule(t *testing.T) {
	table := &roleRuleExecutor{
		roleKey: "cashier_role",
		hit:     map[string]any{"requires_manager_pin": true},
		miss:    map[string]any{"requires_manager_pin": false},
	}
	runner.Register(table)
	t.Cleanup(func() { runner.Register(nil) })

	if out := EvaluatePOSOverringPolicy(tillScope("pos_cashier"), 600, "", "void"); !out.RequiresManagerPin {
		t.Fatalf("a till cashier's void skipped the cashier rule: %+v (roles asked %v)", out, table.seen)
	}
	if out := EvaluatePOSOverringPolicy(tillScope("manager"), 600, "pos_user", "price_override"); !out.RequiresManagerPin {
		t.Fatalf("a caller-supplied pos_user role skipped the cashier rule: %+v (roles asked %v)", out, table.seen)
	}
	if out := EvaluatePOSOverringPolicy(tillScope("pos_supervisor"), 600, "", "void"); out.RequiresManagerPin || table.seen[2] != "supervisor" {
		t.Fatalf("a till supervisor was not asked as supervisor: %+v (roles asked %v)", out, table.seen)
	}
	// The void path asks with the caller's own role.
	if err := validateVoidOverringPolicy(tillScope("pos_cashier"), 600, false); err == nil {
		t.Fatal("a till cashier voided without the manager PIN the cashier rule asks for")
	}
}
