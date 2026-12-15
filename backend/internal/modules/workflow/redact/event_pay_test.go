package redact

import "testing"

// A consumer without the pay permissions gets a payroll event without its
// figures, and pay figures are dropped wherever else they sit.
func TestEventPayloadWithoutPay(t *testing.T) {
	payslip := EventPayloadWithoutPay("payslip.paid", map[string]any{
		"employee_id": "e1", "net_pay": 4200.0, "gross_pay": 5000.0, "period": "2026-09",
	})
	if _, kept := payslip["net_pay"]; kept {
		t.Fatalf("net pay must not reach a consumer without the pay permissions: %v", payslip)
	}
	if _, kept := payslip["gross_pay"]; kept || payslip["employee_id"] != "e1" || payslip["period"] != "2026-09" {
		t.Fatalf("only the figures are dropped: %v", payslip)
	}
	run := EventPayloadWithoutPay("payroll_run.approved", map[string]any{
		"run_number": "PR-1", "total_gross": 1.0, "total_net": 1.0, "total_tax": 1.0, "employee_count": 3,
	})
	for _, field := range []string{"total_gross", "total_net", "total_tax"} {
		if _, kept := run[field]; kept {
			t.Fatalf("a payroll run's %s must be dropped: %v", field, run)
		}
	}
	if run["run_number"] != "PR-1" {
		t.Fatalf("the run stays named: %v", run)
	}
	other := EventPayloadWithoutPay("customer.created", map[string]any{
		"name": "Zamalek Cafe", "amount": 12.5, "employee": map[string]any{"full_name": "Mona", "salary": 9000.0},
	})
	if other["amount"] != 12.5 || other["name"] != "Zamalek Cafe" {
		t.Fatalf("an ordinary record keeps its amounts: %v", other)
	}
	if _, kept := other["employee"].(map[string]any)["salary"]; kept {
		t.Fatalf("a salary nested in another record is dropped too: %v", other)
	}
	if EventPayloadWithoutPay("payslip.paid", nil) != nil {
		t.Fatal("no payload stays no payload")
	}
}
