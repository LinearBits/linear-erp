package service

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

func TestEvaluateCommissionLogicUnavailable(t *testing.T) {
	r := evaluateCommissionLogic(t.Context(), commissionCalcInput{EmployeeID: "emp-1", SaleID: "sale-1", Base: 1000}, "")
	if r.Used {
		t.Fatalf("expected used=false without logic engine, got %+v", r)
	}
}

func TestCalculateCommissionNoLogicEngine(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	out, err := testService(newFakeCRUD()).CalculateCommission(scopedCtx("manager"), CalculateCommissionInput{
		EmployeeID: "emp-1",
		SaleID:     "sale-1",
		SaleTotal:  1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out["used_logic"] != false {
		t.Fatalf("expected no logic engine, got %v", out)
	}
	if convAmount, ok := out["commission_amount"].(float64); !ok || convAmount != 0 {
		t.Fatalf("expected zero commission without logic engine, got %v", out["commission_amount"])
	}
}

// A preview that cannot be worked out (here, the company's currency cannot
// be read) is an error, not "0 commission".
func TestCalculateCommissionReportsFailure(t *testing.T) {
	f := newFakeCRUD()
	f.rows["Company"] = nil
	if _, err := testService(f).CalculateCommission(scopedCtx("manager"), CalculateCommissionInput{
		EmployeeID: "emp-1", SaleTotal: 1000,
	}); err == nil {
		t.Fatal("a failed preview must return its error")
	}
}
