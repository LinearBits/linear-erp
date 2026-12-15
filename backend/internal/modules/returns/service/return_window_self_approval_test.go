package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// A supervisor ringing a late return does not approve its window override
// with their own PIN: another supervisor or manager does.
func TestReturnWindowOverride_RefusesSelfApproval(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-old", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().AddDate(0, 0, -75).UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
	})
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crud.NewCRUDPort(repo)},
		roleByUserAuthz{authztest.RealAuthorizationPort(), map[string]string{"sup-1": "supervisor", "sup-2": "supervisor"}})
	ctx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "sup-1", Role: "admin", BaseRoleType: "tenant_admin"})

	for approver, want := range map[string]bool{"sup-1": false, "sup-2": true} {
		tok, err := approval.Issue(approver, "t1", "c1",
			approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "sale-old"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
			SaleID: "sale-old", ApprovalToken: tok, Reason: "late",
			Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if out.Valid != want {
			t.Fatalf("approved by %s: valid=%v want %v (%s)", approver, out.Valid, want, out.Reason)
		}
		if !want && (out.ReasonCode != plugincaps.ReturnRefusalWindowExpired || !strings.Contains(out.Reason, "your own")) {
			t.Fatalf("self-approval refusal = %q (%s)", out.ReasonCode, out.Reason)
		}
	}
}
