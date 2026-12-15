package service

import (
	"testing"

	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

func TestCalculateCommissionNamesTheAppliedRule(t *testing.T) {
	cases := []struct {
		name     string
		rule     map[string]any
		amount   float64
		wantType string
		wantRate any
	}{
		{"percentage", map[string]any{"name": "Floor staff", "rate_percent": 5.0}, 50, "percentage", 5.0},
		{"fixed amount", map[string]any{"name": "Flat bonus", "commission_type": "fixed_amount", "rate_percent": 12.5}, 12.5, "fixed_amount", 12.5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withLogic(t, logicinvoke.ResolveResult{}, false)
			f := newFakeCRUD()
			f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r1", tc.rule)}
			out, err := testService(f).CalculateCommission(scopedCtx("manager"), CalculateCommissionInput{
				EmployeeID: "u1", SaleTotal: 1000, SalesChannel: "pos",
			})
			if err != nil {
				t.Fatal(err)
			}
			if out["commission_amount"] != tc.amount || out["commission_rule_id"] != "r1" {
				t.Fatalf("preview = %#v", out)
			}
			if out["rule_name"] != tc.rule["name"] || out["commission_type"] != tc.wantType || out["rate"] != tc.wantRate {
				t.Fatalf("rule details = %#v", out)
			}
		})
	}
}

func TestCalculateCommissionWithoutARuleNamesNone(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	out, err := testService(newFakeCRUD()).CalculateCommission(scopedCtx("manager"), CalculateCommissionInput{
		EmployeeID: "u1", SaleTotal: 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["rule_name"]; ok {
		t.Fatalf("no rule applied, got %#v", out)
	}
	if _, ok := out["rate"]; ok {
		t.Fatalf("no rule applied, got %#v", out)
	}
}
