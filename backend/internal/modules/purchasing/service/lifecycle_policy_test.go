package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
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

func TestSubmitPurchaseOrder_RequiresRFQBlocksAutoApproveWithoutRFQ(t *testing.T) {
	exec := &stubPOPolicyRunner{out: map[string]any{"allowed": true, "auto_approve": true, "requires_rfq": true}}
	runner.Register(exec)
	t.Cleanup(func() { runner.Register(nil) })

	f := newPurchasingFixture(t, "draft")
	f.otherApprover = true
	ctx := adminCtx()
	po, err := crud.NewCRUDPort(f.repo).Get(ctx, "PurchaseOrder", "po-1")
	if err != nil {
		t.Fatalf("get po: %v", err)
	}
	if err := f.domain.submit(ctx, po); err != nil {
		t.Fatalf("submit without rfq_id: %v", err)
	}
	if po["status"] == "approved" {
		t.Fatalf("PO requiring an RFQ without rfq_id must not auto-approve: %#v", po)
	}

	f2 := newPurchasingFixture(t, "draft")
	f2.otherApprover = true
	poWithRFQ, err := crud.NewCRUDPort(f2.repo).Get(ctx, "PurchaseOrder", "po-1")
	if err != nil {
		t.Fatalf("get po2: %v", err)
	}
	poWithRFQ["rfq_id"] = "rfq-1"
	if err := f2.domain.submit(ctx, poWithRFQ); err != nil {
		t.Fatalf("submit with rfq_id: %v", err)
	}
	if poWithRFQ["status"] != "approved" || poWithRFQ["approved_by"] != "policy:"+purchasingPOPolicyLogicKey {
		t.Fatalf("PO with rfq_id should auto-approve via policy, got status=%v approved_by=%v", poWithRFQ["status"], poWithRFQ["approved_by"])
	}
}
