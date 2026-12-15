package service

import (
	"strings"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// A blocked or archived customer's order is refused, not sent for approval.
func TestSalesOrderConfirmGate_RefusesABlockedCustomer(t *testing.T) {
	for _, change := range []map[string]any{{"status": "blocked"}, {"archived": true}} {
		svc, repo, ctx := salesOrderApprovalFixture(t)
		if _, err := repo.Update(ctx, "Customer", "cust-1", change); err != nil {
			t.Fatal(err)
		}
		patch := map[string]any{"status": salesOrderConfirmed}
		err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch)
		if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "blocked or archived") {
			t.Fatalf("%v: err %v, want the order refused", change, err)
		}
	}
}

// Credit promised on confirmed orders not invoiced yet counts against the
// limit: 800 owed + 150 confirmed + this 100 is past 1000. An invoiced or
// cancelled order no longer counts.
func TestSalesOrderConfirmGate_CountsConfirmedOrdersNotInvoiced(t *testing.T) {
	svc, repo, ctx := salesOrderApprovalFixture(t)
	repo.Seed("SalesOrder", map[string]any{"id": "so-done", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "status": "confirmed", "total": 500.0, "converted_to_invoice": true})
	repo.Seed("SalesOrder", map[string]any{"id": "so-off", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "status": "cancelled", "total": 500.0, "converted_to_invoice": false})
	patch := map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil || patch["status"] != salesOrderConfirmed {
		t.Fatalf("with no open orders: patch %+v err %v, want confirmed", patch, err)
	}
	repo.Seed("SalesOrder", map[string]any{"id": "so-open", "tenant_id": "t1", "company_id": "c1", "customer_id": "cust-1", "status": "processing", "total": 150.0, "converted_to_invoice": false})
	patch = map[string]any{"status": salesOrderConfirmed}
	if err := svc.salesOrderConfirmGate(ctx, approvalOrder(100), patch); err != nil {
		t.Fatal(err)
	}
	note, _ := patch["approval_note"].(string)
	if patch["status"] != salesOrderPendingApproval || !strings.Contains(note, "confirmed orders not invoiced yet") {
		t.Fatalf("patch = %+v, want pending_approval naming the open orders", patch)
	}
}
