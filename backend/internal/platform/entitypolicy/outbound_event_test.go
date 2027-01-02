package entitypolicy

import (
	"encoding/json"
	"strings"
	"testing"
)

func mustNotMention(t *testing.T, name string, payload map[string]any, words ...string) {
	t.Helper()
	raw, _ := json.Marshal(payload)
	for _, w := range words {
		if strings.Contains(string(raw), w) {
			t.Errorf("%s: outbound payload carries %q: %s", name, w, raw)
		}
	}
}

func TestOutboundEventPayloadMixedSeparators(t *testing.T) {
	t.Parallel()
	got := OutboundEventPayload("order.created", map[string]any{
		"  Bank-Account NUMBER ": "private",
		"API KEY":                "private",
		"Token Count":            42,
		"Pay Roll_Run":           map[string]any{"Net Pay": "private", "id": "p1"},
	})
	mustNotMention(t, "mixed separators", got, "private")
	if payroll, ok := got["Pay Roll_Run"].(map[string]any); !ok || payroll["id"] != "p1" || got["Token Count"] != 42 {
		t.Fatalf("safe fields lost: %v", got)
	}
}

func BenchmarkOutboundEventPayload(b *testing.B) {
	payload := map[string]any{
		"id": "o1", "customer_id": "c1", "created_at": "2026-12-26",
		"items": []any{
			map[string]any{"id": "i1", "quantity": 2, "price": 1.5, "sku": "A"},
			map[string]any{"id": "i2", "quantity": 3, "price": 2.5, "sku": "B"},
		},
		"payment": map[string]any{"card_number": "private", "amount": 10.5},
	}
	b.ReportAllocs()
	for b.Loop() {
		OutboundEventPayload("order.created", payload)
	}
}

func TestOutboundEventPayloadDropsPayAndCredentials(t *testing.T) {
	employee := map[string]any{
		"id": "e1", "full_name": "Nour Samir", "email": "nour@example.test", "job_title": "Cashier",
		"salary": 6500.0, "salary_type": "monthly", "hourly_rate": 41.5,
		"bank_account_number": "EG380019000500000000263180002", "bank_name": "Banque Misr",
		"social_security_number": "29001011234567", "tax_id": "312-456-789",
		"pos_pin_hash": "$2a$10$abc", "badge_id": "B-77",
	}
	words := []string{"6500", "monthly", "41.5", "EG38", "Banque Misr", "29001011234567", "312-456-789", "$2a$", "B-77"}

	hired := OutboundEventPayload("employee.hired", clone(employee))
	mustNotMention(t, "employee.hired", hired, words...)
	if hired["full_name"] != "Nour Samir" || hired["job_title"] != "Cashier" {
		t.Errorf("directory fields must stay: %v", hired)
	}

	updated := OutboundEventPayload("entity.updated", map[string]any{
		"entity_type": "Employee", "record": clone(employee), "previous": clone(employee),
		"changes": []any{map[string]any{"salary": 7000.0, "bank_name": "CIB"}},
	})
	mustNotMention(t, "entity.updated", updated, append(words, "7000", "CIB")...)

	nested := OutboundEventPayload("leave.approved", map[string]any{"employee": clone(employee), "days": 3})
	mustNotMention(t, "nested employee", nested, words...)

	own := map[string]any{"custom_fields": map[string]any{"passport_number": "A123"}, "full_name": "Nour Samir"}
	mustNotMention(t, "an employee's own fields", OutboundEventPayload("entity.updated", map[string]any{"entity_type": "Employee", "record": clone(own)}), "A123")
	if kept := OutboundEventPayload("customer.updated", clone(own)); kept["custom_fields"] == nil {
		t.Error("a customer's own fields were dropped")
	}

	// A customer's tax id is business data, not pay.
	customer := OutboundEventPayload("entity.updated", map[string]any{"entity_type": "Customer", "tax_id": "312-456-789", "bank_name": "CIB", "salary": 1})
	if customer["tax_id"] != "312-456-789" || customer["bank_name"] != "CIB" {
		t.Errorf("customer fields were dropped: %v", customer)
	}
	if _, ok := customer["salary"]; ok {
		t.Error("salary is dropped on any record")
	}
}

func TestOutboundEventPayloadDropsPayrollAmounts(t *testing.T) {
	paid := OutboundEventPayload("payslip.paid", map[string]any{
		"payroll_run_id": "r1", "employee_id": "e1", "net_pay": 5321.75, "journal_entry_id": "j1", "status": "paid",
	})
	mustNotMention(t, "payslip.paid", paid, "5321.75")
	if paid["employee_id"] != "e1" || paid["status"] != "paid" {
		t.Errorf("identifiers must stay: %v", paid)
	}
	finalized := OutboundEventPayload("payslip.finalized", map[string]any{"payroll_run_id": "r1", "net_pay": 5321.75, "gross_pay": 6500.0})
	mustNotMention(t, "payslip.finalized", finalized, "5321.75", "6500")

	run := OutboundEventPayload("payroll_run.approved", map[string]any{
		"run_number": "PR-0001", "employee_count": 7, "currency": "EGP",
		"total_gross": 45500.0, "total_deductions": 3100.5, "total_tax": 2200.25, "total_net": 40199.25,
	})
	mustNotMention(t, "payroll_run.approved", run, "45500", "3100.5", "2200.25", "40199.25")
	if run["run_number"] != "PR-0001" || run["employee_count"] != 7 {
		t.Errorf("run identity must stay: %v", run)
	}

	slip := OutboundEventPayload("entity.updated", map[string]any{
		"entity_type": "Payslip", "id": "s1", "base_salary": 6500.0, "tax_amount": 410.0, "total_earnings": 6900.0,
		"cost_recovered": 81.0, "advance_recovered": 82.0, "one_off_taxable": 83.0, "commission_pay": 84.0,
		"lines": []any{map[string]any{"name": "Basic", "amount": 6500.0}},
	})
	mustNotMention(t, "payslip record", slip, "6500", "410", "6900", "81", "82", "83", "84")

	raise := OutboundEventPayload("entity.created", map[string]any{
		"entity_type": "EmployeeChange", "kind": "pay", "changes": map[string]any{"salary": 7100.0, "overtime_pay": 1.5, "job_title": "Baker"},
	})
	mustNotMention(t, "a planned raise", raise, "7100", "1.5")
	if raise["changes"].(map[string]any)["job_title"] != "Baker" {
		t.Errorf("a change that is no pay must stay: %v", raise)
	}

	// What a payroll record brings about elsewhere shows no more than it does.
	journal := OutboundEventPayload("entity.created", map[string]any{
		"entity_type": "JournalEntry", "reference_type": "payroll_run", "description": "Payroll run PR-0001", "total_debit": 6500.0,
		"entries":     []any{map[string]any{"account_code": "2110", "debit": 0, "credit": 6500.0}},
		"raw_payload": map[string]any{"entries": []any{map[string]any{"account_code": "6000", "debit": 6500.0}}},
	})
	mustNotMention(t, "the posting of a payroll run", journal, "6500")
	if journal["description"] != "Payroll run PR-0001" || journal["entries"].([]any)[0].(map[string]any)["account_code"] != "2110" {
		t.Errorf("what the posting is about must stay: %v", journal)
	}
	mustNotMention(t, "a payroll run that waits for approval", OutboundEventPayload("approval.requested", map[string]any{
		"entity_type": "ApprovalWorkflow", "record_type": "payroll_run", "amount": 6500.0,
	}), "6500")
	mustNotMention(t, "the notice about it", OutboundEventPayload("entity.created", map[string]any{
		"entity_type": "Notification", "about_type": "payroll_run", "message": "PR-0001 · USD 6500.00",
		"metadata": map[string]any{"params": map[string]any{"amount": "USD 6500.00", "amount_value": 6500}},
	}), "6500")
	sold := OutboundEventPayload("entity.created", map[string]any{
		"entity_type": "JournalEntry", "reference_type": "sale", "entries": []any{map[string]any{"debit": 1050.0}},
	})
	if sold["entries"].([]any)[0].(map[string]any)["debit"] != 1050.0 {
		t.Errorf("the posting of a sale lost its amounts: %v", sold)
	}

	// "amount" on an invoice is not pay.
	invoice := OutboundEventPayload("invoice.paid", map[string]any{"entity_type": "Invoice", "amount": 1050.0, "lines": []any{map[string]any{"amount": 525.0}}})
	raw, _ := json.Marshal(invoice)
	if !strings.Contains(string(raw), "1050") || !strings.Contains(string(raw), "525") {
		t.Errorf("invoice amounts were dropped: %s", raw)
	}
}

func TestOutboundEventPayloadKeepsTheInputIntact(t *testing.T) {
	in := map[string]any{"entity_type": "Employee", "salary": 1.0, "nested": map[string]any{"password": "x"}}
	_ = OutboundEventPayload("entity.updated", in)
	if in["salary"] != 1.0 || in["nested"].(map[string]any)["password"] != "x" {
		t.Fatalf("the event's own payload was modified: %v", in)
	}
	if OutboundEventPayload("x", nil) != nil {
		t.Fatal("nil stays nil")
	}
}

func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
