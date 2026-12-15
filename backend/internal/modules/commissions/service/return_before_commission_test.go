package service

import (
	"context"
	"testing"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	commissionstypes "github.com/LinearBits/linear-erp/internal/modules/commissions/types"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// A return whose ReturnCompleted ran before the sale's commission was booked
// found nothing to claw back; booking the commission claws it back then, and
// a later redelivery of that ReturnCompleted adds nothing. Voided returns and
// other sales' returns are not counted.
func TestOnSaleCreatedClawsBackReturnsCompletedBefore(t *testing.T) {
	withLogic(t, logicinvoke.ResolveResult{}, false)
	f := newFakeCRUD()
	f.rows[commissionstypes.EntityCommissionRule] = []map[string]any{rule("r", map[string]any{"rate_percent": 10.0})}
	f.rows["Sale"] = []map[string]any{{"id": "sale-1", "status": "partially_refunded"}}
	f.rows["Return"] = []map[string]any{
		{"id": "ret-1", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "status": "completed", "subtotal": 30.0, "return_number": "R-1"},
		{"id": "ret-void", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-1", "status": "completed", "subtotal": 30.0, "voided": true},
		{"id": "ret-other", "tenant_id": "t1", "company_id": "c1", "sale_id": "sale-2", "status": "completed", "subtotal": 30.0},
	}
	svc := testService(f)
	ret := events.Event{Type: events.ReturnCompleted, TenantID: "t1", CompanyID: "c1", EntityID: "ret-1", Payload: map[string]any{"return_id": "ret-1"}}
	if err := svc.onReturnCompleted(context.Background(), ret); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 {
		t.Fatalf("a return before the commission clawed back %+v", f.created)
	}
	if err := svc.onSaleCreated(context.Background(), saleEvent(map[string]any{"employee_id": "u1", "net_amount": 100.0})); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 2 {
		t.Fatalf("created %+v, want the entry and one clawback", f.created)
	}
	sale, claw := f.created[0], f.created[1]
	if sale["entry_type"] != "sale" || sale["commission_amount"] != 10.0 {
		t.Fatalf("entry = %+v", sale)
	}
	if claw["entry_type"] != "return_clawback" || claw["commission_amount"] != -3.0 || claw["return_id"] != "ret-1" ||
		claw["source_entry_id"] != sale["id"] || claw["adjustment_reason"] != "return R-1" {
		t.Fatalf("clawback = %+v", claw)
	}
	if err := svc.onReturnCompleted(context.Background(), ret); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 2 {
		t.Fatalf("redelivered ReturnCompleted clawed back again: %+v", f.created)
	}
}
