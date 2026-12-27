package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// A hook subscribed to "*" gets every event of its workspace at an outside URL,
// and the body is stored on the delivery row. Pay, bank details, government ids
// and credentials never go into it.
func TestSubscribedHookNeverReceivesPayOrBankDetails(t *testing.T) {
	repo := &stubWebhookRepo{
		listByEntity: map[string][]map[string]any{
			webhookEntity: {{
				"id": "wh-1", "url": "https://8.8.8.8/hook", "secret": testEncryptedSecret,
				"events": []any{"*"}, "status": "active",
			}},
		},
	}
	bus := events.NewBus()
	deps := webhookTestDeps(repo, bus)
	deps.PluginEnabled = func(_ context.Context, _, _ string) (bool, error) { return true, nil }
	svc := newStubbedService(repo, deps)
	svc.SubscribeToEventBus()

	employee := func() map[string]any {
		return map[string]any{
			"entity_type": "Employee", "id": "e1", "full_name": "Nour Samir", "job_title": "Cashier",
			"salary": 6543.21, "salary_type": "monthly", "hourly_rate": 41.57,
			"bank_account_number": "EG380019000500000000263180002", "bank_name": "Banque Misr",
			"social_security_number": "29001011234567", "tax_id": "312-456-789", "pos_pin_hash": "$2a$10$abc",
		}
	}
	for _, evt := range []events.Event{
		{Type: events.EmployeeHired, EntityID: "e1", Payload: employee()},
		{Type: events.EmployeeTerminated, EntityID: "e1", Payload: employee()},
		{Type: events.EntityUpdated, EntityID: "e1", Payload: employee()},
		{Type: events.PayslipPaid, EntityID: "s1", Payload: map[string]any{"employee_id": "e1", "net_pay": 5321.75, "status": "paid"}},
		{Type: events.PayslipFinalized, EntityID: "s1", Payload: map[string]any{"net_pay": 5321.75, "gross_pay": 6543.21}},
		{Type: events.PayrollRunApproved, EntityID: "r1", Payload: map[string]any{"run_number": "PR-1", "total_gross": 45500.5, "total_net": 40199.25, "total_tax": 2200.25, "total_deductions": 3100.5}},
		{Type: events.EntityCreated, EntityID: "j1", Payload: map[string]any{
			"entity_type": "JournalEntry", "reference_type": "payroll_run", "total_debit": 45500.5,
			"entries": []any{map[string]any{"account_name": "Salaries Payable", "credit": 40199.25}},
		}},
	} {
		evt.TenantID, evt.CompanyID, evt.DedupKey = "t1", "c1", "k-"+string(evt.Type)
		if ok, _ := bus.PublishSkipping(context.Background(), evt, nil); !ok {
			t.Fatalf("%s: delivery was not queued", evt.Type)
		}
	}
	if len(repo.queued) != 7 {
		t.Fatalf("queued %d deliveries, want 7", len(repo.queued))
	}
	raw, _ := json.Marshal(repo.queued)
	body := string(raw)
	for _, leak := range []string{
		"6543.21", "monthly", "41.57", "EG38", "Banque Misr", "29001011234567", "312-456-789", "$2a$",
		"5321.75", "45500.5", "40199.25", "2200.25", "3100.5",
		"salary", "hourly_rate", "bank_", "tax_id", "net_pay", "gross_pay", "total_gross", "total_net", "pin_hash",
	} {
		if strings.Contains(body, leak) {
			t.Errorf("a queued delivery carries %q", leak)
		}
	}
	for _, kept := range []string{"Nour Samir", "Cashier", "PR-1", `"employee_id":"e1"`, "employee.hired", "payslip.paid"} {
		if !strings.Contains(body, kept) {
			t.Errorf("the delivery lost %q", kept)
		}
	}
}
