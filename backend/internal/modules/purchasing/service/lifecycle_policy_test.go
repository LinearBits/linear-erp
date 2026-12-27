package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

func TestGenericWriteKeepsPurchaseOrdersDraft(t *testing.T) {
	if err := entitypolicy.PrepareGenericCreate("PurchaseOrder", map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("creating a draft: %v", err)
	}
	if err := entitypolicy.PrepareGenericCreate("PurchaseOrder", map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected a generic create as cancelled to fail")
	}
	rejected := map[string]any{"status": "rejected"}
	if err := entitypolicy.PrepareGenericUpdate("PurchaseOrder", rejected, map[string]any{"status": "draft"}); err != nil {
		t.Fatalf("reworking a rejected order: %v", err)
	}
	if err := entitypolicy.PrepareGenericUpdate("PurchaseOrder", rejected, map[string]any{"status": "cancelled"}); err == nil {
		t.Fatal("expected cancelling by a direct update to fail")
	}
	if err := entitypolicy.PrepareGenericUpdate("PurchaseOrder", map[string]any{"status": "submitted"}, map[string]any{"status": "approved"}); err == nil {
		t.Fatal("expected approving by a direct update to fail")
	}
}

// A received or partially received order is not in cancel's From statuses:
// it is short-closed instead, and the message says so.
func TestCancelPurchaseOrderWithReceiptsSaysCloseInstead(t *testing.T) {
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	repo := testutil.NewMockEntityRepository()
	svc := &DomainService{deps: pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo)}, authz: allowAll{}}
	for _, status := range []string{"partially_received", "received", "closed"} {
		err := svc.cancel(ctx, map[string]any{"id": "po-1", "status": status})
		if err == nil || !strings.Contains(err.Error(), "close it instead") && !strings.Contains(err.Error(), "cannot be cancelled") {
			t.Fatalf("cancel of a %s order: %v", status, err)
		}
	}
}

// fromRFQ makes order po-1 the one an award raised.
func (f *purchasingFixture) fromRFQ() {
	f.repo.Seed("RFQ", map[string]any{
		"id": "rfq-1", "rfq_number": "RFQ-1", "status": rfqAwarded, "awarded_supplier_id": "v-1", "company_id": "c1",
		"raw_payload": map[string]any{"awarded_purchase_order": map[string]any{"purchase_order_id": "po-1"}},
	})
}

// A company's own rule that asks for quotations holds an order back until it
// comes from an awarded request for quotation. The platform's rule only
// recommends them.
func TestPurchaseOrderPolicyRequiresRFQ(t *testing.T) {
	rule := map[string]any{"allowed": true, "auto_approve": true, "requires_rfq": true, "reason": "three_quotes_above_300"}
	for _, action := range []string{"submit", "approve"} {
		t.Run(action, func(t *testing.T) {
			usePOPolicy(t, rule)
			f := newPurchasingFixture(t, "draft")
			_, err := f.act(adminCtx(), action)
			if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "(three quotes above 300). Create a request for quotation and award it") {
				t.Fatalf("%s without quotations: err = %v, want a refusal that says what to do", action, err)
			}
			if f.status(t) != "draft" {
				t.Fatalf("a refused order is %s", f.status(t))
			}

			f.fromRFQ()
			out, err := f.act(adminCtx(), action)
			if err != nil || f.status(t) != "approved" {
				t.Fatalf("%s of an awarded order = %v, %v, stored %s, want it approved", action, out, err, f.status(t))
			}
		})
	}
	t.Run("the platform's rule", func(t *testing.T) {
		usePOPolicy(t, map[string]any{"allowed": true, "requires_rfq": true, "reason": "rfq_recommended"}).source = "platform"
		f := newPurchasingFixture(t, "draft")
		f.otherApprover = true
		out, err := f.act(adminCtx(), "submit")
		if err != nil || f.status(t) != "submitted" || out["message"] != "Purchase order submitted" {
			t.Fatalf("submit = %v, %v, stored %s, want it submitted", out, err, f.status(t))
		}
		po, err := f.repo.Get(context.Background(), "PurchaseOrder", "po-1")
		if err != nil {
			t.Fatal(err)
		}
		payload, _ := po["raw_payload"].(map[string]any)
		if want := map[string]any{"requires_rfq": true, "reason": "rfq_recommended"}; !reflect.DeepEqual(payload["po_policy"], want) {
			t.Fatalf("noted %v, want %v", payload["po_policy"], want)
		}
	})
}

// The policy is told how far an order is below what the supplier's contract
// asks for. Only a contract that runs today, in the order's currency, counts.
func TestPurchaseOrderPolicyKnowsTheContractMinimum(t *testing.T) {
	exec := usePOPolicy(t, map[string]any{"allowed": true})
	f := newPurchasingFixture(t, "draft")
	po, _ := f.repo.Get(context.Background(), "PurchaseOrder", "po-1")
	po["currency"], po["subtotal"] = "USD", 440.0
	f.repo.Seed("PurchaseOrder", po)
	f.repo.Seed("VendorContract",
		map[string]any{"id": "ended", "vendor_id": "v-1", "status": "active", "minimum_order_amount": 9000.0, "end_date": "2020-01-31"},
		map[string]any{"id": "later", "vendor_id": "v-1", "status": "active", "minimum_order_amount": 9000.0, "start_date": "2999-01-01"},
		map[string]any{"id": "euro", "vendor_id": "v-1", "status": "active", "minimum_order_amount": 9000.0, "currency": "EUR"},
		map[string]any{"id": "over", "vendor_id": "v-1", "status": "terminated", "minimum_order_amount": 9000.0},
		map[string]any{"id": "other", "vendor_id": "v-2", "status": "active", "minimum_order_amount": 9000.0},
		map[string]any{"id": "now", "vendor_id": "v-1", "status": "active", "minimum_order_amount": 500.0, "currency": "USD", "start_date": "2020-01-01", "end_date": "2999-01-01"},
	)
	if _, err := f.act(adminCtx(), "submit"); err != nil {
		t.Fatal(err)
	}
	if got := exec.inputs[0]["contract_shortfall"]; got != 60.0 {
		t.Fatalf("the policy was told of a shortfall of %v, want 60", got)
	}
}

// The policy is asked on every way to an approved order, and a rule that is not
// the company's own only where it always was.
func TestPurchaseOrderPolicyRefusesDirectApproval(t *testing.T) {
	refusal := map[string]any{"allowed": false, "reason": "supplier_on_hold"}
	for _, status := range []string{"draft", "submitted"} {
		t.Run(status, func(t *testing.T) {
			exec := usePOPolicy(t, refusal)
			f := newPurchasingFixture(t, status)
			if _, err := f.act(adminCtx(), "approve"); !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "supplier on hold") {
				t.Fatalf("approve = %v, want the policy's refusal", err)
			}
			if f.status(t) != status {
				t.Fatalf("a refused order is %s", f.status(t))
			}
			exec.source = "platform"
			if _, err := f.act(adminCtx(), "approve"); err != nil || f.status(t) != "approved" {
				t.Fatalf("approve under the platform's rule = %v, stored %s", err, f.status(t))
			}
		})
	}
	t.Run("a submitted order routed again", func(t *testing.T) {
		exec := usePOPolicy(t, refusal)
		f := newPurchasingFixture(t, "submitted")
		f.otherApprover = true
		if _, err := f.act(adminCtx(), "approve"); !apperr.IsBadRequest(err) || len(f.requests(t)) != 0 {
			t.Fatalf("approve = %v with %d requests, want the policy's refusal", err, len(f.requests(t)))
		}
		exec.out = map[string]any{"allowed": true, "reason": "new_supplier"}
		out, err := f.act(adminCtx(), "approve")
		if err != nil || out["message"] != "Purchase order sent for approval (new supplier)" {
			t.Fatalf("approve = %v, %v, want the rule's reason in the answer", out, err)
		}
		requests := f.requests(t)
		if len(requests) != 1 {
			t.Fatalf("%d requests, want 1", len(requests))
		}
		if payload, _ := requests[0]["raw_payload"].(map[string]any); payload["reference"] != "PO-1 (new supplier)" {
			t.Fatalf("the approvers read %v, want the number and the rule's reason", payload["reference"])
		}
	})
}
