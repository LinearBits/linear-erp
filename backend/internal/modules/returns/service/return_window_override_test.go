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

type approverAuthz struct{ plugincaps.AuthorizationPort }

func (approverAuthz) Authorize(_ context.Context, req plugincaps.AuthorizeRequest) plugincaps.AuthorizeResult {
	return plugincaps.AuthorizeResult{Allowed: req.UserID == "mgr-1"}
}

func TestReturnWindowOverrideTokenIsBoundAndSingleUse(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-old", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().AddDate(0, 0, -75).UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
	})
	crudPort := crud.NewCRUDPort(repo)
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crudPort}, approverAuthz{authztest.RealAuthorizationPort()})
	ctx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", BaseRoleType: "tenant_admin"})

	validate := func(token string) *plugincaps.ValidateReturnResponse {
		t.Helper()
		out, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
			SaleID: "sale-old", ReturnWindowDays: 90, ApprovalToken: token, Reason: "late",
			Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	issue := func(b approval.Binding) string {
		tok, err := approval.Issue("mgr-1", "t1", "c1", b, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}

	if out := validate(issue(approval.Binding{Action: approval.ActionVoidSale, ResourceID: "sale-old"})); out.Valid {
		t.Fatal("a void approval must not override the return window")
	}
	if out := validate(issue(approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "other-sale"})); out.Valid {
		t.Fatal("an override approved for another sale must not apply")
	}
	tok := issue(approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "sale-old"})
	if out := validate(tok); !out.Valid || out.ReturnWindowDays != 90 {
		t.Fatalf("bound override rejected: %+v", out)
	}
	if out := validate(tok); out.Valid || !strings.Contains(out.Reason, "already been used") {
		t.Fatalf("override token was accepted twice or the refusal was not explained: %+v", out)
	}
	if out := validate(""); out.Valid || !strings.Contains(out.Reason, "manager or supervisor approval is required") {
		t.Fatalf("override without approval: %+v", out)
	}
	windowToken := issue(approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "sale-old"})
	short, err := e.ValidateReturn(ctx, plugincaps.ValidateReturnRequest{
		SaleID: "sale-old", ReturnWindowDays: 70, ApprovalToken: windowToken, Reason: "late",
		Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	})
	if err != nil || short == nil || short.Valid || !strings.Contains(short.Reason, "approved window of 70 days has also expired") {
		t.Fatalf("expired approved window: %+v, %v", short, err)
	}
	if out := validate(windowToken); !out.Valid {
		t.Fatalf("expired extension consumed a valid token: %+v", out)
	}
}

// validateReturn is a preview open to return:view: it must not spend the
// approval the cashier then processes the return with.
func TestValidateReturnPreviewLeavesTheWindowApprovalUsable(t *testing.T) {
	approval.SetSigningSecret("test-secret")
	approval.SetNonceStore(nil)
	t.Cleanup(func() { approval.SetSigningSecret(""); approval.SetNonceStore(nil) })

	repo := testutil.NewMockEntityRepository()
	repo.Seed("Sale", map[string]any{
		"id": "sale-old", "tenant_id": "t1", "company_id": "c1", "status": "completed",
		"created_at": time.Now().AddDate(0, 0, -75).UTC().Format(time.RFC3339),
		"items":      []any{map[string]any{"product_id": "p1", "quantity": 1.0, "unit_price": 10.0, "line_total": 10.0}},
	})
	e := NewReturnEngine(pluginkit.SalesPolicyFromRegistry(pluginkit.NewServiceRegistry()), crudSalesLookup{repo: crud.NewCRUDPort(repo)}, approverAuthz{authztest.RealAuthorizationPort()})
	ctx := tenant.WithScope(context.Background(),
		tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin", BaseRoleType: "tenant_admin"})
	token, err := approval.Issue("mgr-1", "t1", "c1",
		approval.Binding{Action: approval.ActionReturnWindowOverride, ResourceID: "sale-old"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	req := plugincaps.ValidateReturnRequest{
		SaleID: "sale-old", ReturnWindowDays: 90, ApprovalToken: token, Reason: "late",
		Items: []plugincaps.ReturnItemItem{{ProductID: "p1", Quantity: 1}},
	}

	for range 2 {
		if out, err := e.ValidateReturn(withReturnPreview(ctx), req); err != nil || !out.Valid {
			t.Fatalf("preview with a valid approval: %+v, %v", out, err)
		}
	}
	if out, err := e.ValidateReturn(ctx, req); err != nil || !out.Valid {
		t.Fatalf("the previewed approval was refused when the return was processed: %+v, %v", out, err)
	}
	if out, err := e.ValidateReturn(ctx, req); err != nil || out.Valid {
		t.Fatalf("the approval was accepted for a second return: %+v, %v", out, err)
	}
}
