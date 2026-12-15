package service

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// roleRuleExecutor is a policy table with one rule on the ERP role "cashier"
// (read from the input's roleKey): its output is hit for that role, miss for
// any other. seen records the roles it was asked about.
type roleRuleExecutor struct {
	roleKey   string
	hit, miss map[string]any
	seen      []any
}

func (e *roleRuleExecutor) Execute(_ context.Context, _ string, input map[string]any, _ string) (*runner.Result, error) {
	e.seen = append(e.seen, input[e.roleKey])
	if input[e.roleKey] == "cashier" {
		return &runner.Result{Output: e.hit}, nil
	}
	return &runner.Result{Output: e.miss}, nil
}

func (*roleRuleExecutor) HasTables(context.Context, string) (bool, error)   { return true, nil }
func (*roleRuleExecutor) IsPublished(context.Context, string) (bool, error) { return true, nil }

// tillScope is a PIN-authenticated till session: its role is the PIN tier
// marker, not the ERP role the policy tables are written for.
func tillScope(role string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: role})
}

func TestEvaluateSalesDiscountApproval_TillCashierHitsTheCashierRule(t *testing.T) {
	table := &roleRuleExecutor{
		roleKey: "role",
		hit:     map[string]any{"requires_manager": true, "auto_approve": false},
		miss:    map[string]any{"requires_manager": false, "auto_approve": true},
	}
	runner.Register(table)
	t.Cleanup(func() { runner.Register(nil) })

	if out := EvaluateSalesDiscountApproval(tillScope("pos_cashier"), 30, "", 200); !out.RequiresManager || out.AutoApprove {
		t.Fatalf("a till cashier's 30%% discount skipped the cashier rule: %+v (roles asked %v)", out, table.seen)
	}
	if out := EvaluateSalesDiscountApproval(tillScope("manager"), 30, "pos_cashier", 200); !out.RequiresManager {
		t.Fatalf("a caller-supplied pos_cashier role skipped the cashier rule: %+v (roles asked %v)", out, table.seen)
	}
	if out := EvaluateSalesDiscountApproval(tillScope("pos_supervisor"), 30, "", 200); out.RequiresManager || table.seen[2] != "supervisor" {
		t.Fatalf("a till supervisor was not asked as supervisor: %+v (roles asked %v)", out, table.seen)
	}
}

// Checkout hands the caller's role to the discount-approval table: a till
// cashier over the role cap is judged by the cashier rule.
func TestEnforceSaleDiscountAuthority_TillCashierHitsTheCashierRule(t *testing.T) {
	table := &roleRuleExecutor{
		roleKey: "role",
		hit:     map[string]any{"auto_approve": true},
		miss:    map[string]any{"auto_approve": false, "requires_manager": true},
	}
	runner.Register(table)
	t.Cleanup(func() { runner.Register(nil) })

	svc := &DefaultService{auth: cappedAuthPort{maxDiscount: 10}}
	p := saleParams{TenantID: "t1", CompanyID: "c1", SaleID: "s1", SessionID: "sess-1", Currency: "USD", Total: decimal.NewFromInt(70)}
	if _, err := svc.enforceSaleDiscountAuthority(tillScope("pos_cashier"), 100, p, 30, 0, nil, 0); err != nil {
		t.Fatalf("the cashier rule approves the discount, but a till cashier was refused: %v (roles asked %v)", err, table.seen)
	}
	if len(table.seen) != 1 || table.seen[0] != "cashier" {
		t.Fatalf("roles asked = %v, want [cashier]", table.seen)
	}
}

func TestEvaluateSalesDiscountApproval_RequiresManager(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	runner.Register(&stubStackLogicExecutor{
		result: &runner.Result{
			Output: map[string]any{
				"requires_manager": true,
				"auto_approve":     false,
				"rejection_reason": "Cashiers require manager approval above 25% discount",
			},
		},
	})
	t.Cleanup(func() { runner.Register(nil) })

	out := EvaluateSalesDiscountApproval(ctx, 30, "cashier", 200)
	if !out.RequiresManager {
		t.Fatal("expected manager approval requirement")
	}
}

// A 20% discount on one line is over a 10% cashier cap even when it is only
// a small share of the whole sale.
func TestEnforceSaleDiscountAuthority_LineOverCapNeedsApproval(t *testing.T) {
	runner.Register(&roleRuleExecutor{
		roleKey: "role",
		hit:     map[string]any{"auto_approve": false, "requires_manager": true},
		miss:    map[string]any{"auto_approve": false, "requires_manager": true},
	})
	t.Cleanup(func() { runner.Register(nil) })

	svc := &DefaultService{auth: cappedAuthPort{maxDiscount: 10}}
	p := saleParams{TenantID: "t1", CompanyID: "c1", SaleID: "s1", SessionID: "sess-1", Currency: "EGP", Total: decimal.NewFromInt(1530)}
	linePct := maxManualLineDiscountPct([]float64{450, 850, 120, 200}, []float64{90, 0, 0, 0}, 0)
	if linePct != 20 {
		t.Fatalf("line pct = %v, want 20", linePct)
	}
	if _, err := svc.enforceSaleDiscountAuthority(tillScope("pos_cashier"), 1620, p, 90, 0, nil, linePct); err == nil {
		t.Fatal("a 20% line discount (5.6% of the sale) passed a 10% cashier cap without approval")
	}
	if _, err := svc.enforceSaleDiscountAuthority(tillScope("pos_cashier"), 1620, p, 45, 0, nil, 10); err != nil {
		t.Fatalf("a line discount at the cap was refused: %v", err)
	}
}

// A coupon or promotion on the sale may be carried in a line discount, but
// only up to its own amount: a 1.00 coupon does not hide 100% off a line.
func TestMaxManualLineDiscountPct_PromotionCoversOnlyItsAmount(t *testing.T) {
	gross, disc := []float64{100, 1000}, []float64{100, 0}
	if got := maxManualLineDiscountPct(gross, disc, 1); got < 98.99 || got > 99.01 {
		t.Fatalf("line pct with a 1.00 coupon = %v, want 99", got)
	}
	if got := maxManualLineDiscountPct(gross, disc, 100); got != 0 {
		t.Fatalf("line pct fully covered by promotions = %v, want 0", got)
	}
}
