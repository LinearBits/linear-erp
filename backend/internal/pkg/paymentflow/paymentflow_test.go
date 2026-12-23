package paymentflow

import "testing"

func TestPaymentFlow(t *testing.T) {
	if !IsOutflow(Out) || IsOutflow(In) {
		t.Fatal("direction decides the flow")
	}
	if Amount(10, 0) != 10 || Amount(10, -2) != 10 || Amount(10, 2) != 20 {
		t.Fatal("amount in base currency")
	}
	if got := SQLIsOutflow("p"); got != "(p.direction = 'out')" {
		t.Fatalf("sql = %s", got)
	}
	if got := SQLAmount("p"); got != "((COALESCE(p.amount, 0) - COALESCE(p.withholding_amount, 0)) * CASE WHEN p.exchange_rate > 0 THEN p.exchange_rate ELSE 1 END)" {
		t.Fatalf("sql amount differs from Amount: %s", got)
	}
}
