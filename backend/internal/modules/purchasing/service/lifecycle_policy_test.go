package service

import (
	"context"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entitypolicy"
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
